package promotions

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/middleware"
	"github.com/roel-c/bc-admin-mcp/internal/session"
	"github.com/roel-c/bc-admin-mcp/internal/tools/shared"
)

// maxArchiveIDs caps promotion ids per archive/unarchive call. BigCommerce
// documents no limit; we match the delete cap so a preview (one GET per id)
// stays reviewable.
const maxArchiveIDs = 40

// PromotionLifecycle holds the tools that apply to promotions of either
// redemption type: archive, unarchive and the store's latest promotion task.
type PromotionLifecycle struct {
	bc    BigCommercePromotionsAPI
	cache *session.Store
}

// NewPromotionLifecycle constructs the lifecycle tool handlers. cache may be
// nil; when set, archive/unarchive drop any cached update previews for the
// affected promotions.
func NewPromotionLifecycle(bc BigCommercePromotionsAPI, cache *session.Store) *PromotionLifecycle {
	return &PromotionLifecycle{bc: bc, cache: cache}
}

// RegisterTools wires marketing/promotions/{archive,unarchive,latest_task}.
func (l *PromotionLifecycle) RegisterTools(reg *discovery.Registry) {
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "marketing/promotions/archive",
		Tier:    middleware.TierR3,
		Summary: "Archive promotions (V3)",
		Description: fmt.Sprintf("POST /v3/promotions/archive. Archives automatic or coupon promotions (max %d ids per call). "+
			"DESTRUCTIVE for coupon promotions: BigCommerce deletes every coupon code the promotion had, "+
			"asynchronously (it can take a few minutes), and unarchiving does NOT bring them back. Archiving also "+
			"removes a promotion from the featured list. Preview lists each promotion and flags coupon "+
			"promotions; pass confirmed=true to execute.", maxArchiveIDs),
		Tool: mcp.NewTool("marketing_promotions_archive",
			mcp.WithDescription("Archive promotions. Coupon promotions lose all their codes. Preview required."),
			mcp.WithArray("promotion_ids", mcp.Description(fmt.Sprintf("Promotion ids to archive (max %d).", maxArchiveIDs)),
				mcp.Items(map[string]any{"type": "integer"}), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Set true after preview to apply.")),
		),
		Handler: l.handleArchive,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "marketing/promotions/unarchive",
		Tier:    middleware.TierR2,
		Summary: "Unarchive promotions (V3)",
		Description: fmt.Sprintf("POST /v3/promotions/unarchive. Restores archived promotions (max %d ids per call). "+
			"Restored promotions go to the bottom of the priority list; coupon codes deleted when the promotion "+
			"was archived are not restored, and a promotion that was featured is not re-featured. "+
			"Preview required; pass confirmed=true to execute.", maxArchiveIDs),
		Tool: mcp.NewTool("marketing_promotions_unarchive",
			mcp.WithDescription("Unarchive promotions. Preview required."),
			mcp.WithArray("promotion_ids", mcp.Description(fmt.Sprintf("Promotion ids to unarchive (max %d).", maxArchiveIDs)),
				mcp.Items(map[string]any{"type": "integer"}), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Set true after preview to apply.")),
		),
		Handler: l.handleUnarchive,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "marketing/promotions/latest_task",
		Tier:    middleware.TierR0,
		Summary: "Get the store's latest promotion task (V3)",
		Description: "GET /v3/promotions/latest-task. Returns the store's single latest long-running promotions task — " +
			"today a coupon code CSV import started by marketing/promotions/coupon/codes/import — with status " +
			"(queued/processing/completed/failed), codes_total/codes_created/codes_failed and failure_details " +
			"(skipped duplicate codes, rows abandoned after repeated failures). A new import replaces the task; " +
			"tasks expire after 7 days, after which this returns status=none.",
		Tool: mcp.NewTool("marketing_promotions_latest_task",
			mcp.WithDescription("Get the latest promotion task (coupon code import progress)."),
		),
		Handler: l.handleLatestTask,
	})
}

func (l *PromotionLifecycle) handleArchive(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return l.handleArchiveToggle(ctx, request, true)
}

func (l *PromotionLifecycle) handleUnarchive(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return l.handleArchiveToggle(ctx, request, false)
}

func (l *PromotionLifecycle) handleArchiveToggle(ctx context.Context, request mcp.CallToolRequest, archive bool) (*mcp.CallToolResult, error) {
	verb, action := "unarchive", "unarchive_promotions"
	if archive {
		verb, action = "archive", "archive_promotions"
	}
	args := request.GetArguments()
	ids, err := requiredPositiveIntIDs(args, "promotion_ids")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	if len(ids) > maxArchiveIDs {
		return shared.ToolError("promotion_ids exceeds max of %d per call", maxArchiveIDs), nil
	}
	ids = dedupeInts(ids)

	if middleware.IsConfirmedFromArgs(args) {
		var callErr error
		if archive {
			callErr = l.bc.ArchivePromotions(ctx, ids)
		} else {
			callErr = l.bc.UnarchivePromotions(ctx, ids)
		}
		if callErr != nil {
			return shared.ToolError("%s failed: %v", verb, callErr), nil
		}
		l.dropCachedPreviews(ctx, ids)
		status := "unarchived"
		if archive {
			status = "archived"
		}
		resp := map[string]any{"status": status, "promotion_ids": ids}
		if archive {
			resp["message"] = "Archived. Coupon codes of archived coupon promotions are being deleted in the background."
		}
		return shared.ToolJSON(resp)
	}

	previews := make([]map[string]any, 0, len(ids))
	var couponIDs, noChangeIDs, missingIDs []int
	for _, id := range ids {
		p, err := l.bc.GetPromotion(ctx, id)
		if err != nil {
			previews = append(previews, map[string]any{"id": id, "error": err.Error()})
			missingIDs = append(missingIDs, id)
			continue
		}
		archived := p.IsArchived != nil && *p.IsArchived
		entry := map[string]any{
			"id":              p.ID,
			"name":            p.Name,
			"status":          p.Status,
			"redemption_type": p.RedemptionType,
			"current_uses":    p.CurrentUses,
			"is_archived":     archived,
		}
		if archived == archive {
			noChangeIDs = append(noChangeIDs, p.ID)
		}
		if strings.EqualFold(p.RedemptionType, bigcommerce.PromotionRedemptionCoupon) {
			entry["coupon_type"] = p.CouponType
			if !archived {
				couponIDs = append(couponIDs, p.ID)
			}
		}
		previews = append(previews, entry)
	}

	resp := map[string]any{
		"status":  "preview",
		"action":  action,
		"count":   len(ids),
		"matched": previews,
	}
	var warnings []string
	if len(noChangeIDs) > 0 {
		state := "not archived"
		if archive {
			state = "already archived"
		}
		warnings = append(warnings, fmt.Sprintf("promotions %v are %s; BigCommerce accepts them without change", noChangeIDs, state))
	}
	if len(missingIDs) > 0 {
		warnings = append(warnings, fmt.Sprintf("promotions %v could not be fetched; BigCommerce silently ignores ids that do not exist", missingIDs))
	}
	if archive {
		if len(couponIDs) > 0 {
			warnings = append(warnings, fmt.Sprintf(
				"coupon promotions %v will lose ALL their coupon codes; BigCommerce deletes them in the background and unarchiving does not restore them",
				couponIDs))
		}
		warnings = append(warnings, "archived promotions are removed from the featured list")
		resp["message"] = "Pass confirmed=true to archive these promotions."
	} else {
		warnings = append(warnings, "unarchived promotions are placed at the bottom of the priority list")
		resp["message"] = "Pass confirmed=true to unarchive these promotions."
	}
	resp["warnings"] = warnings
	return shared.ToolJSON(resp)
}

// dropCachedPreviews invalidates cached update-preview snapshots so a later
// update confirm re-fetches the promotion.
func (l *PromotionLifecycle) dropCachedPreviews(ctx context.Context, ids []int) {
	if l.cache == nil {
		return
	}
	c := l.cache.ForContext(ctx)
	for _, id := range ids {
		c.Delete(fmt.Sprintf("promotion_update:%d", id))
		c.Delete(fmt.Sprintf("coupon_update:%d", id))
	}
}

func (l *PromotionLifecycle) handleLatestTask(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	task, err := l.bc.GetLatestPromotionTask(ctx)
	if err != nil {
		return shared.ToolError("get latest promotion task failed: %v", err), nil
	}
	if task == nil {
		return shared.ToolJSON(map[string]any{
			"status":  "none",
			"message": "The store has no promotion task (none started, or the last one expired after 7 days).",
		})
	}
	return shared.ToolJSON(map[string]any{"task": task})
}

// dedupeInts drops repeated ids, keeping first-seen order.
func dedupeInts(in []int) []int {
	seen := make(map[int]struct{}, len(in))
	out := make([]int, 0, len(in))
	for _, v := range in {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
