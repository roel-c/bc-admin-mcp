package b2b

import (
	"context"
	"fmt"
	"net/url"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/middleware"
	"github.com/roel-c/bc-admin-mcp/internal/tools/shared"
)

// ============================================================
// Channel tools
// ============================================================

func (ct *CompanyTools) registerChannelTools(reg *discovery.Registry) {
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/channels/list",
		Tier:    middleware.TierR0,
		Summary: "List storefront channels known to B2B Edition",
		Tool: mcp.NewTool("b2b_channels_list",
			mcp.WithDescription("List storefront channels as seen by B2B Edition. Note: the B2B `id` and BigCommerce `channelId` differ."),
		),
		Handler: ct.handleChannelList,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/channels/get",
		Tier:    middleware.TierR0,
		Summary: "Get a B2B channel by BigCommerce channel ID",
		Tool: mcp.NewTool("b2b_channels_get",
			mcp.WithDescription("Get a single storefront channel by its BigCommerce channel ID."),
			mcp.WithNumber("channel_id", mcp.Description("BigCommerce channel ID"), mcp.Required()),
		),
		Handler: ct.handleChannelGet,
	})
}

func (ct *CompanyTools) handleChannelList(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	channels, err := ct.bc.ListB2BChannels(ctx)
	if err != nil {
		return shared.ToolError("failed to list B2B channels: %v", err), nil
	}
	return shared.ToolJSON(map[string]any{"total": len(channels), "channels": channels})
}

func (ct *CompanyTools) handleChannelGet(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "channel_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	ch, err := ct.bc.GetB2BChannel(ctx, id)
	if err != nil {
		return shared.ToolError("failed to get B2B channel %d: %v", id, err), nil
	}
	return shared.ToolJSON(map[string]any{"channel": ch})
}

// ============================================================
// Order tools
// ============================================================

func (ct *CompanyTools) registerOrderTools(reg *discovery.Registry) {
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/orders/list",
		Tier:    middleware.TierR0,
		Summary: "List orders with B2B data (company, PO number, extra fields), one page at a time",
		Tool: mcp.NewTool("b2b_orders_list",
			mcp.WithDescription("List orders from B2B Edition, one page per call, with company IDs, PO numbers and (with show_extra) extra fields. The endpoint also returns B2C and guest orders unless filtered by company_id. Use orders/management/list for full order details. Times accept RFC3339 or Unix seconds. Returns total_count so you can page with offset."),
			mcp.WithNumber("company_id", mcp.Description("Only orders for this B2B company ID.")),
			mcp.WithNumber("bc_order_id", mcp.Description("Only this BigCommerce order ID (not the B2B order ID).")),
			mcp.WithString("created_after", mcp.Description("Orders created after this time (RFC3339 or Unix seconds).")),
			mcp.WithString("created_before", mcp.Description("Orders created before this time.")),
			mcp.WithString("modified_after", mcp.Description("Orders updated after this time.")),
			mcp.WithString("modified_before", mcp.Description("Orders updated before this time.")),
			mcp.WithString("sort_by", mcp.Description("createdAt or updatedAt (default updatedAt)."), mcp.Enum("createdAt", "updatedAt")),
			mcp.WithString("order_by", mcp.Description("DESC (default) or ASC."), mcp.Enum("DESC", "ASC")),
			mcp.WithBoolean("show_extra", mcp.Description("Include order extra-field values.")),
			mcp.WithArray("channel_ids", mcp.Description("Only orders from these storefront channel IDs."), mcp.Items(map[string]any{"type": "number"})),
			mcp.WithNumber("limit", mcp.Description("Page size, 1-250 (default 50).")),
			mcp.WithNumber("offset", mcp.Description("Results to skip (default 0).")),
		),
		Handler: ct.handleOrderList,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/orders/get",
		Tier:    middleware.TierR0,
		Summary: "Get the B2B view of an order (PO number, company, extra fields)",
		Tool: mcp.NewTool("b2b_orders_get",
			mcp.WithDescription("Get the B2B Edition view of an order by its BigCommerce order ID (not the B2B order ID). Includes PO number, company linkage, and extra fields. Retries briefly when B2B Edition has not indexed a newly created Management API order yet."),
			mcp.WithNumber("bc_order_id", mcp.Description("BigCommerce order ID"), mcp.Required()),
		),
		Handler: ct.handleOrderGet,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/orders/update",
		Tier:    middleware.TierR1,
		Summary: "Set an order's PO number and/or extra fields",
		Tool: mcp.NewTool("b2b_orders_update",
			mcp.WithDescription("Update the B2B purchase-order number and/or extra fields on an order (by BigCommerce order ID). Waits briefly for B2B indexing after Management API order creates. Preview → confirm."),
			mcp.WithNumber("bc_order_id", mcp.Description("BigCommerce order ID"), mcp.Required()),
			mcp.WithString("po_number", mcp.Description("Purchase-order number to set.")),
			mcp.WithString("extra_fields_json", mcp.Description(`Optional JSON array: [{"fieldName":"...","fieldValue":"..."}]`)),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to apply.")),
		),
		Handler: ct.handleOrderUpdate,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/orders/assign_customer_orders",
		Tier:    middleware.TierR2,
		Summary: "Assign a customer's historical orders to their company",
		Tool: mcp.NewTool("b2b_orders_assign_customer_orders",
			mcp.WithDescription("Associate a buyer's pre-existing BigCommerce orders with their Company account. Useful for orders placed before the buyer joined the company. customer_id is the BigCommerce customer ID (not the B2B user ID). Preview → confirm."),
			mcp.WithNumber("customer_id", mcp.Description("BigCommerce customer ID"), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to apply.")),
		),
		Handler: ct.handleOrderAssignCustomer,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/orders/reassign",
		Tier:    middleware.TierR2,
		Summary: "Reassign a customer's orders to a company by customer group (Dependent-behavior stores only)",
		Tool: mcp.NewTool("b2b_orders_reassign",
			mcp.WithDescription("Reassign all of a customer's orders to a different company by BigCommerce customer group ID. Only supported on stores using legacy Dependent Companies behavior — not Independent behavior. Preview → confirm."),
			mcp.WithNumber("customer_id", mcp.Description("BigCommerce customer ID"), mcp.Required()),
			mcp.WithNumber("bc_group_id", mcp.Description("BigCommerce customer group ID for the target company"), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to apply.")),
		),
		Handler: ct.handleOrderReassign,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/orders/extra_fields",
		Tier:    middleware.TierR0,
		Summary: "List extra-field definitions configured for orders",
		Tool: mcp.NewTool("b2b_orders_extra_fields",
			mcp.WithDescription("List the extra-field (custom field) definitions configured for B2B Edition orders."),
			mcp.WithNumber("limit", mcp.Description("Max results (default 10).")),
			mcp.WithNumber("offset", mcp.Description("Results to skip (default 0).")),
		),
		Handler: ct.handleOrderExtraFields,
	})
}

const (
	b2bOrderListDefaultLimit = 50
	b2bOrderListMaxLimit     = 250
)

func (ct *CompanyTools) handleOrderList(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	p := bigcommerce.B2BOrderListParams{Limit: b2bOrderListDefaultLimit}

	for key, dst := range map[string]*int{"company_id": &p.CompanyID, "bc_order_id": &p.BCOrderID} {
		if _, ok := args[key]; !ok {
			continue
		}
		v, err := shared.ReadPositiveInt(args, key)
		if err != nil {
			return shared.ToolError("%s", err.Error()), nil
		}
		*dst = v
	}
	for key, dst := range map[string]*int64{
		"created_after":   &p.MinCreated,
		"created_before":  &p.MaxCreated,
		"modified_after":  &p.MinModified,
		"modified_before": &p.MaxModified,
	} {
		v, err := shared.ReadOptionalUnixTime(args, key)
		if err != nil {
			return shared.ToolError("%s", err.Error()), nil
		}
		*dst = v
	}
	if p.MinCreated > 0 && p.MaxCreated > 0 && p.MinCreated >= p.MaxCreated {
		return shared.ToolError("created_after must be earlier than created_before"), nil
	}
	if p.MinModified > 0 && p.MaxModified > 0 && p.MinModified >= p.MaxModified {
		return shared.ToolError("modified_after must be earlier than modified_before"), nil
	}

	if v, ok := args["sort_by"].(string); ok && v != "" {
		if v != "createdAt" && v != "updatedAt" {
			return shared.ToolError("sort_by must be createdAt or updatedAt"), nil
		}
		p.SortBy = v
	}
	if v, ok := args["order_by"].(string); ok && v != "" {
		if v != "ASC" && v != "DESC" {
			return shared.ToolError("order_by must be ASC or DESC"), nil
		}
		p.OrderBy = v
	}
	p.ShowExtra = shared.ReadBool(args, "show_extra")

	channels, err := parseB2BChannelIDsArg(args, "channel_ids")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	p.ChannelIDs = channels

	if _, ok := args["limit"]; ok {
		v, err := shared.ReadPositiveInt(args, "limit")
		if err != nil || v > b2bOrderListMaxLimit {
			return shared.ToolError("limit must be between 1 and %d", b2bOrderListMaxLimit), nil
		}
		p.Limit = v
	}
	if v, ok := args["offset"].(float64); ok {
		if v < 0 || v != float64(int(v)) {
			return shared.ToolError("offset must be a whole number >= 0"), nil
		}
		p.Offset = int(v)
	}

	page, err := ct.bc.ListB2BOrders(ctx, p)
	if err != nil {
		return shared.ToolError("failed to list B2B orders: %v", err), nil
	}
	out := map[string]any{
		"orders":      page.Orders,
		"count":       len(page.Orders),
		"total_count": page.TotalCount,
		"offset":      page.Offset,
		"limit":       page.Limit,
	}
	if next := page.Offset + len(page.Orders); next < page.TotalCount && len(page.Orders) > 0 {
		out["next_offset"] = next
	}
	return shared.ToolJSON(out)
}

func (ct *CompanyTools) handleOrderGet(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "bc_order_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	// Newly created Management API orders can take a few seconds to appear in
	// B2B Edition — wait briefly instead of forcing the agent to sleep/retry.
	order, err := ct.waitForB2BOrder(ctx, id, false)
	if err != nil {
		return shared.ToolError("failed to get B2B order %d: %v", id, err), nil
	}
	return shared.ToolJSON(map[string]any{"order": order})
}

func (ct *CompanyTools) handleOrderUpdate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "bc_order_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	payload := bigcommerce.B2BOrderUpdate{}
	hasField := false
	if v, ok := args["po_number"].(string); ok && v != "" {
		payload.PONumber = v
		hasField = true
	}
	if ef, eerr := parseB2BExtraFieldsJSON(args, "extra_fields_json"); eerr != nil {
		return shared.ToolError("%s", eerr.Error()), nil
	} else if len(ef) > 0 {
		payload.ExtraFields = ef
		hasField = true
	}
	if !hasField {
		return shared.ToolError("provide po_number and/or extra_fields_json"), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":      "preview",
			"action":      "update_b2b_order",
			"bc_order_id": id,
			"payload":     payload,
			"message":     fmt.Sprintf("Will update B2B fields on order %d. Pass confirmed=true.", id),
		})
	}

	// Wait for B2B indexing before PUT — updates 404 while the order is still
	// catching up from a Management API create.
	if _, err := ct.waitForB2BOrder(ctx, id, false); err != nil {
		return shared.ToolError("failed to resolve B2B order %d before update: %v", id, err), nil
	}
	order, err := ct.bc.UpdateB2BOrder(ctx, id, payload)
	if err != nil {
		return shared.ToolError("failed to update B2B order %d: %v", id, err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "updated", "bc_order_id": id, "order": order})
}

func (ct *CompanyTools) handleOrderAssignCustomer(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "customer_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":      "preview",
			"action":      "assign_customer_orders_to_company",
			"customer_id": id,
			"message":     fmt.Sprintf("Will associate BigCommerce customer %d's existing orders with their company. Pass confirmed=true.", id),
		})
	}

	if err := ct.bc.AssignCustomerOrdersToCompany(ctx, id); err != nil {
		return shared.ToolError("failed to assign customer %d orders: %v", id, err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "assigned", "customer_id": id})
}

func (ct *CompanyTools) handleOrderReassign(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "customer_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	groupID, err := shared.ReadPositiveInt(args, "bc_group_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":      "preview",
			"action":      "reassign_orders_to_company",
			"customer_id": id,
			"bc_group_id": groupID,
			"message":     fmt.Sprintf("Will reassign customer %d's orders to customer group %d. Dependent-behavior stores only. Pass confirmed=true.", id, groupID),
		})
	}

	if err := ct.bc.ReassignOrdersToCompany(ctx, id, groupID); err != nil {
		return shared.ToolError("failed to reassign customer %d orders: %v", id, err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "reassigned", "customer_id": id, "bc_group_id": groupID})
}

func (ct *CompanyTools) handleOrderExtraFields(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	params := url.Values{}
	if v, ok := args["limit"].(float64); ok && v > 0 {
		params.Set("limit", fmt.Sprintf("%d", int(v)))
	}
	if v, ok := args["offset"].(float64); ok && v >= 0 {
		params.Set("offset", fmt.Sprintf("%d", int(v)))
	}
	defs, err := ct.bc.ListB2BOrderExtraFields(ctx, params.Encode())
	if err != nil {
		return shared.ToolError("failed to list B2B order extra fields: %v", err), nil
	}
	return shared.ToolJSON(map[string]any{"total": len(defs), "extra_fields": defs})
}
