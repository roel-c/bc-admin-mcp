package promotions

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/middleware"
	"github.com/roel-c/bc-admin-mcp/internal/tools/shared"
)

// importCSVHeader is the exact header BigCommerce requires on an import file.
const importCSVHeader = "code,max_uses,max_uses_per_customer,valid_from,valid_until"

// maxImportFileBytes leaves headroom under BigCommerce's 20 MB request cap
// for the multipart envelope.
const maxImportFileBytes = bigcommerce.MaxCouponImportBytes - 64*1024

// maxImportErrorsReported mirrors BigCommerce, which reports at most 20 rows.
const maxImportErrorsReported = 20

// importSampleSize is how many codes the import preview shows.
const importSampleSize = 5

// maxRescheduleIDs is BigCommerce's per-request cap on /reschedulecodes.
const maxRescheduleIDs = 250

// Date bounds BigCommerce enforces on code schedules (32-bit Unix time).
var (
	scheduleMinTime = time.Unix(0, 0).UTC()
	scheduleMaxTime = time.Date(2038, 1, 19, 3, 14, 7, 0, time.UTC)
)

// registerBulkTools wires the coupon-code tools added after the original
// list / create_single / generate_bulk / delete set.
func (cc *CouponCodes) registerBulkTools(reg *discovery.Registry) {
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "marketing/promotions/coupon/codes/find",
		Tier:    middleware.TierR0,
		Summary: "Find a coupon code by its string across all promotions (V3)",
		Description: "GET /v3/promotions/codes?code=…. Looks one code up store-wide and returns it with its " +
			"promotion_id, uses and schedule. Use it to answer \"which promotion is code X on?\" without " +
			"listing every promotion's codes.",
		Tool: mcp.NewTool("marketing_promotions_coupon_codes_find",
			mcp.WithDescription("Find a coupon code by its exact string, store-wide."),
			mcp.WithString("code", mcp.Description("The coupon code string."), mcp.Required()),
		),
		Handler: cc.handleFind,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "marketing/promotions/coupon/codes/delete_by_code",
		Tier:    middleware.TierR3,
		Summary: "Delete a coupon code by its string (V3)",
		Description: "DELETE /v3/promotions/codes?code=… — destructive. Deletes one code by its string, whichever " +
			"promotion it is on. The preview looks the code up first and shows its promotion and uses; " +
			"BigCommerce answers 204 even when the code does not exist. Preview required; pass confirmed=true to execute.",
		Tool: mcp.NewTool("marketing_promotions_coupon_codes_delete_by_code",
			mcp.WithDescription("Delete a coupon code by its string. Preview required."),
			mcp.WithString("code", mcp.Description("The coupon code string."), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Set true after preview to apply.")),
		),
		Handler: cc.handleDeleteByCode,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "marketing/promotions/coupon/codes/reschedule",
		Tier:    middleware.TierR2,
		Summary: "Set or clear the validity window on coupon codes (V3)",
		Description: fmt.Sprintf("PUT /v3/promotions/{promotion_id}/reschedulecodes. Sets a custom validity window "+
			"(schedule={valid_from, valid_until}) on up to %d codes of a BULK coupon promotion, or resets them to "+
			"the promotion's own schedule (clear_schedule=true). Atomic: one id that does not exist or belongs to "+
			"another promotion fails the whole request. The window must fall within the promotion's start and end "+
			"dates (checked locally), and valid_until may be null only if the promotion has no end date. Archived "+
			"promotions cannot be rescheduled. Takes effect on redemption immediately. Preview required.",
			maxRescheduleIDs),
		Tool: mcp.NewTool("marketing_promotions_coupon_codes_reschedule",
			mcp.WithDescription("Set or clear the custom validity window on coupon codes of a BULK promotion."),
			mcp.WithNumber("promotion_id", mcp.Description("Parent promotion id (must be coupon_type=BULK)."), mcp.Required()),
			mcp.WithArray("code_ids", mcp.Description(fmt.Sprintf("Coupon code ids (max %d), from codes/list.", maxRescheduleIDs)),
				mcp.Items(map[string]any{"type": "integer"}), mcp.Required()),
			mcp.WithObject("schedule", mcp.Description("New window: {valid_from, valid_until} as RFC3339, e.g. 2026-09-01T00:00:00+00:00. valid_until null = no end (only if the promotion has no end date). Omit when clear_schedule=true.")),
			mcp.WithBoolean("clear_schedule", mcp.Description("Set true to reset the codes to the promotion's schedule instead of setting a window.")),
			mcp.WithBoolean("confirmed", mcp.Description("Set true after preview to apply.")),
		),
		Handler: cc.handleReschedule,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "marketing/promotions/coupon/codes/import",
		Tier:    middleware.TierR2,
		Summary: "Import coupon codes from a CSV (V3)",
		Description: "POST /v3/promotions/{promotion_id}/import-codes (multipart importfile). Imports codes into a " +
			"BULK coupon promotion from a CSV whose header is exactly `" + importCSVHeader + "`; every row " +
			"needs all five columns (blank values allowed except code). Give the CSV inline as `csv` for small " +
			"lists, or as `file_path` relative to BC_UPLOAD_DIR for large files (≤20 MB). The tool validates every " +
			"row locally first (code charset/length, whole-number limits, RFC3339 dates, windows inside the " +
			"promotion's dates) and reports up to 20 bad rows; codes repeated within the file are flagged since " +
			"BigCommerce skips them. On confirm the import is queued and runs in the background: follow it with " +
			"marketing/promotions/latest_task. One import runs per store at a time, and re-uploading an identical " +
			"file is rejected. R2 high-risk (each code grants a discount); preview required.",
		Tool: mcp.NewTool("marketing_promotions_coupon_codes_import",
			mcp.WithDescription("Import coupon codes from a CSV into a BULK coupon promotion. Preview required."),
			mcp.WithNumber("promotion_id", mcp.Description("Parent promotion id (must be coupon_type=BULK and not archived)."), mcp.Required()),
			mcp.WithString("csv", mcp.Description("Inline CSV text, header line first. Use this or file_path.")),
			mcp.WithString("file_path", mcp.Description("CSV file path relative to BC_UPLOAD_DIR, ending in .csv. Use this or csv.")),
			mcp.WithString("file_name", mcp.Description("Upload file name for inline csv (default coupon-codes.csv); must end in .csv.")),
			mcp.WithBoolean("confirmed", mcp.Description("Set true after preview to apply.")),
		),
		Handler: cc.handleImport,
	})
}

// ---------------------------------------------------------------------------
// find / delete_by_code
// ---------------------------------------------------------------------------

func (cc *CouponCodes) handleFind(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	code, ok := readOptionalString(request.GetArguments(), "code")
	if !ok {
		return shared.ToolError("code is required"), nil
	}
	codes, err := cc.bc.FindCouponCodes(ctx, code)
	if err != nil {
		return shared.ToolError("find coupon code failed: %v", err), nil
	}
	resp := map[string]any{"code": code, "found": len(codes) > 0, "matches": codes}
	if len(codes) == 0 {
		resp["message"] = fmt.Sprintf("No coupon code %q exists in the store.", code)
	}
	return shared.ToolJSON(resp)
}

func (cc *CouponCodes) handleDeleteByCode(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	code, ok := readOptionalString(args, "code")
	if !ok {
		return shared.ToolError("code is required"), nil
	}

	if middleware.IsConfirmedFromArgs(args) {
		if err := cc.bc.DeleteCouponCodeByCode(ctx, code); err != nil {
			return shared.ToolError("delete coupon code failed: %v", err), nil
		}
		return shared.ToolJSON(map[string]any{"status": "deleted", "code": code})
	}

	matches, err := cc.bc.FindCouponCodes(ctx, code)
	if err != nil {
		return shared.ToolError("failed to look up coupon code %q: %v", code, err), nil
	}
	if len(matches) == 0 {
		return shared.ToolJSON(map[string]any{
			"status":  "not_found",
			"code":    code,
			"message": fmt.Sprintf("No coupon code %q exists in the store; nothing to delete.", code),
		})
	}
	return shared.ToolJSON(map[string]any{
		"status":  "preview",
		"action":  "delete_coupon_code_by_code",
		"code":    code,
		"matches": matches,
		"message": "Pass confirmed=true to permanently delete this coupon code.",
	})
}

// ---------------------------------------------------------------------------
// reschedule
// ---------------------------------------------------------------------------

func (cc *CouponCodes) handleReschedule(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "promotion_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	codeIDs, err := requiredPositiveIntIDs(args, "code_ids")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	codeIDs = dedupeInts(codeIDs)
	if len(codeIDs) > maxRescheduleIDs {
		return shared.ToolError("code_ids exceeds BigCommerce's max of %d per call", maxRescheduleIDs), nil
	}

	clear := shared.ReadBool(args, "clear_schedule")
	rawSched, hasSched := args["schedule"]
	hasSched = hasSched && rawSched != nil
	if clear == hasSched {
		return shared.ToolError("provide exactly one of schedule (to set a window) or clear_schedule=true (to reset to the promotion's schedule)"), nil
	}
	var sched *bigcommerce.CouponCodeSchedule
	if hasSched {
		if sched, err = parseCodeSchedule(rawSched); err != nil {
			return shared.ToolError("%s", err.Error()), nil
		}
	}

	parent, err := cc.bc.GetPromotion(ctx, id)
	if err != nil {
		return shared.ToolError("failed to fetch parent promotion %d: %v", id, err), nil
	}
	if err := requireBulkCouponPromotion(parent, "reschedule"); err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	if sched != nil {
		if err := checkScheduleWithinPromotion(sched, parent); err != nil {
			return shared.ToolError("%s", err.Error()), nil
		}
	}

	if !middleware.IsConfirmedFromArgs(args) {
		what := "set the custom validity window on"
		if clear {
			what = "reset to the promotion's schedule"
		}
		return shared.ToolJSON(map[string]any{
			"status":       "preview",
			"action":       "reschedule_coupon_codes",
			"promotion_id": id,
			"code_ids":     codeIDs,
			"schedule":     sched,
			"parent":       promotionWindow(parent),
			"message": fmt.Sprintf("Will %s %d code(s) on promotion %d. The change applies to redemption immediately; "+
				"any id not on this promotion fails the whole request. Pass confirmed=true to execute.", what, len(codeIDs), id),
		})
	}

	if err := cc.bc.RescheduleCouponCodes(ctx, id, codeIDs, sched); err != nil {
		return shared.ToolError("reschedule failed: %v", err), nil
	}
	status := "rescheduled"
	if clear {
		status = "schedule_cleared"
	}
	return shared.ToolJSON(map[string]any{
		"status":       status,
		"promotion_id": id,
		"code_ids":     codeIDs,
		"schedule":     sched,
	})
}

// requireBulkCouponPromotion refuses AUTOMATIC, SINGLE and archived
// promotions, which BigCommerce rejects for bulk code operations.
func requireBulkCouponPromotion(p *bigcommerce.Promotion, op string) error {
	if p.IsArchived != nil && *p.IsArchived {
		return fmt.Errorf("promotion %d is archived; unarchive it (marketing/promotions/unarchive) before %s", p.ID, op)
	}
	if p.RedemptionType == bigcommerce.PromotionRedemptionAutomatic {
		return fmt.Errorf("promotion %d is AUTOMATIC; %s requires a COUPON promotion with coupon_type=BULK", p.ID, op)
	}
	if !strings.EqualFold(p.CouponType, bigcommerce.CouponTypeBulk) {
		return fmt.Errorf("promotion %d has coupon_type=%q; %s requires coupon_type=BULK", p.ID, p.CouponType, op)
	}
	return nil
}

func promotionWindow(p *bigcommerce.Promotion) map[string]any {
	return map[string]any{
		"name":        p.Name,
		"coupon_type": p.CouponType,
		"status":      p.Status,
		"start_date":  p.StartDate,
		"end_date":    p.EndDate,
	}
}

// checkScheduleWithinPromotion applies BigCommerce's code-window rules
// locally: valid_until after valid_from, the window inside the promotion's
// start/end dates, and an open end only when the promotion has no end date.
func checkScheduleWithinPromotion(s *bigcommerce.CouponCodeSchedule, p *bigcommerce.Promotion) error {
	from, err := time.Parse(time.RFC3339, s.ValidFrom)
	if err != nil {
		return fmt.Errorf("schedule.valid_from must be RFC3339: %v", err)
	}
	var until *time.Time
	if s.ValidUntil != nil {
		u, err := time.Parse(time.RFC3339, *s.ValidUntil)
		if err != nil {
			return fmt.Errorf("schedule.valid_until must be RFC3339: %v", err)
		}
		until = &u
	}
	return checkWindow(from, until, p, "schedule")
}

func checkWindow(from time.Time, until *time.Time, p *bigcommerce.Promotion, label string) error {
	if !from.After(scheduleMinTime) || from.After(scheduleMaxTime) {
		return fmt.Errorf("%s.valid_from must be after 1970-01-01 and no later than 2038-01-19T03:14:07Z", label)
	}
	if until != nil {
		if !until.After(from) {
			return fmt.Errorf("%s.valid_until must be after valid_from", label)
		}
		if until.After(scheduleMaxTime) {
			return fmt.Errorf("%s.valid_until must be no later than 2038-01-19T03:14:07Z", label)
		}
	}
	if start, err := time.Parse(time.RFC3339, p.StartDate); err == nil && from.Before(start) {
		return fmt.Errorf("%s.valid_from %s is before the promotion's start_date %s", label, from.Format(time.RFC3339), p.StartDate)
	}
	if p.EndDate != "" {
		end, err := time.Parse(time.RFC3339, p.EndDate)
		if err == nil {
			if until == nil {
				return fmt.Errorf("%s.valid_until is required because the promotion ends at %s", label, p.EndDate)
			}
			if until.After(end) {
				return fmt.Errorf("%s.valid_until %s is after the promotion's end_date %s", label, until.Format(time.RFC3339), p.EndDate)
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// import
// ---------------------------------------------------------------------------

// importRowError is one invalid CSV row, numbered by file line (header = 1)
// to match BigCommerce's own error rows.
type importRowError struct {
	Row      int      `json:"row"`
	Messages []string `json:"messages"`
}

// importCheck is the result of validating an import file locally.
type importCheck struct {
	Rows            int
	Sample          []string
	Errors          []importRowError
	ErrorsTruncated bool
	Duplicates      []string
	DuplicateCount  int
}

func (cc *CouponCodes) handleImport(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "promotion_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	fileName, data, err := cc.readImportFile(args)
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	parent, err := cc.bc.GetPromotion(ctx, id)
	if err != nil {
		return shared.ToolError("failed to fetch parent promotion %d: %v", id, err), nil
	}
	if err := requireBulkCouponPromotion(parent, "code import"); err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	check, err := validateImportCSV(data, parent)
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	if len(check.Errors) > 0 {
		return shared.ToolErrorJSON(map[string]any{
			"status":           "invalid",
			"promotion_id":     id,
			"rows":             check.Rows,
			"errors":           check.Errors,
			"errors_truncated": check.ErrorsTruncated,
			"message": "The file has rows BigCommerce would reject; nothing was uploaded. " +
				"Rows are numbered by file line (header = 1). Fix them and try again.",
		}), nil
	}

	warnings := []string{}
	if check.DuplicateCount > 0 {
		warnings = append(warnings, fmt.Sprintf("%d code(s) repeat an earlier row (compared case-insensitively) and will be skipped by BigCommerce: %v",
			check.DuplicateCount, check.Duplicates))
	}
	if parent.MaxUses != nil && *parent.MaxUses > 0 {
		warnings = append(warnings, fmt.Sprintf("the promotion's max_uses=%d also caps these codes; rows with a blank max_uses inherit it", *parent.MaxUses))
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":       "preview",
			"action":       "import_coupon_codes",
			"promotion_id": id,
			"file_name":    fileName,
			"size_bytes":   len(data),
			"rows":         check.Rows,
			"sample_codes": check.Sample,
			"parent":       promotionWindow(parent),
			"warnings":     warnings,
			"message": fmt.Sprintf("Will import %d code(s) into promotion %d. The import runs in the background; "+
				"check marketing/promotions/latest_task for progress. Pass confirmed=true to execute.", check.Rows, id),
		})
	}

	task, err := cc.bc.ImportCouponCodes(ctx, id, fileName, data)
	if err != nil {
		return importErrorResult(err), nil
	}
	resp := map[string]any{
		"status":       "import_started",
		"promotion_id": id,
		"rows":         check.Rows,
		"task":         task,
		"message":      "Import queued. Poll marketing/promotions/latest_task until status is completed or failed.",
	}
	if len(warnings) > 0 {
		resp["warnings"] = warnings
	}
	return shared.ToolJSON(resp)
}

// readImportFile returns the upload file name and bytes from exactly one of
// the csv (inline) or file_path (BC_UPLOAD_DIR) arguments.
func (cc *CouponCodes) readImportFile(args map[string]any) (string, []byte, error) {
	inline, hasInline := readOptionalString(args, "csv")
	path, hasPath := readOptionalString(args, "file_path")
	if hasInline == hasPath {
		return "", nil, fmt.Errorf("provide exactly one of csv (inline text) or file_path (relative to BC_UPLOAD_DIR)")
	}
	const limit = "the coupon import limit of 20MB"
	if hasPath {
		if !strings.EqualFold(filepath.Ext(path), ".csv") {
			return "", nil, fmt.Errorf("file_path must end in .csv")
		}
		resolved, _, err := shared.ResolveUploadPath(cc.uploadDir, path, maxImportFileBytes, limit)
		if err != nil {
			return "", nil, err
		}
		data, err := shared.ReadUploadFile(resolved, maxImportFileBytes, limit)
		if err != nil {
			return "", nil, err
		}
		return filepath.Base(resolved), stripBOM(data), nil
	}
	name := "coupon-codes.csv"
	if s, ok := readOptionalString(args, "file_name"); ok {
		name = filepath.Base(s)
	}
	if !strings.EqualFold(filepath.Ext(name), ".csv") {
		return "", nil, fmt.Errorf("file_name must end in .csv")
	}
	if len(inline) > maxImportFileBytes {
		return "", nil, fmt.Errorf("csv exceeds %s", limit)
	}
	return name, stripBOM([]byte(inline)), nil
}

// stripBOM drops a leading UTF-8 byte-order mark, which spreadsheet exports
// often add and which would make the header line fail BigCommerce's exact match.
func stripBOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
}

// validateImportCSV checks an import file against BigCommerce's documented
// rules. A structural problem (unreadable CSV, wrong header, no rows) is
// returned as an error; per-row problems are collected in the result.
func validateImportCSV(data []byte, parent *bigcommerce.Promotion) (*importCheck, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1 // column counts are reported per row below
	r.ReuseRecord = false

	header, err := r.Read()
	if err == io.EOF {
		return nil, fmt.Errorf("the import file is empty")
	}
	if err != nil {
		return nil, fmt.Errorf("the import file is not valid CSV: %v", err)
	}
	if strings.Join(header, ",") != importCSVHeader {
		return nil, fmt.Errorf("the header line must be exactly: %s", importCSVHeader)
	}

	check := &importCheck{}
	seen := map[string]struct{}{}
	addErr := func(row int, msgs []string) {
		if len(check.Errors) >= maxImportErrorsReported {
			check.ErrorsTruncated = true
			return
		}
		check.Errors = append(check.Errors, importRowError{Row: row, Messages: msgs})
	}

	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			// A malformed quote can desynchronise every later row, so stop at
			// the first parse error rather than guessing at the rest.
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				addErr(pe.Line, []string{"not valid CSV: " + pe.Err.Error()})
				check.ErrorsTruncated = true
				break
			}
			return nil, fmt.Errorf("the import file is not valid CSV: %v", err)
		}
		line, _ := r.FieldPos(0)
		check.Rows++
		if len(rec) != 5 {
			addErr(line, []string{fmt.Sprintf("Expected 5 columns, found %d.", len(rec))})
			continue
		}
		if msgs := validateImportRow(rec, parent); len(msgs) > 0 {
			addErr(line, msgs)
			continue
		}
		code := rec[0]
		key := strings.ToLower(code)
		if _, dup := seen[key]; dup {
			check.DuplicateCount++
			if len(check.Duplicates) < 20 {
				check.Duplicates = append(check.Duplicates, code)
			}
			continue
		}
		seen[key] = struct{}{}
		if len(check.Sample) < importSampleSize {
			check.Sample = append(check.Sample, code)
		}
	}
	if check.Rows == 0 {
		return nil, fmt.Errorf("the import file has a header but no code rows")
	}
	return check, nil
}

// validateImportRow returns BigCommerce-style messages for one 5-column row.
func validateImportRow(rec []string, parent *bigcommerce.Promotion) []string {
	var msgs []string
	code, maxUses, maxPerCust, fromS, untilS := rec[0], rec[1], rec[2], rec[3], rec[4]

	if err := validateCouponCodeCharset(code); err != nil || code == "0" {
		msgs = append(msgs, "code must be 1-50 characters using only letters, numbers, spaces, underscores and hyphens, and cannot be 0.")
	}
	for _, f := range []struct{ name, v string }{{"max_uses", maxUses}, {"max_uses_per_customer", maxPerCust}} {
		if f.v == "" {
			continue
		}
		n, err := strconv.ParseInt(f.v, 10, 64)
		if err != nil || n < 0 || n > 2147483647 {
			msgs = append(msgs, f.name+" must be a whole number from 0 to 2147483647.")
		}
	}

	var from time.Time
	var until *time.Time
	var dateErr bool
	if fromS != "" {
		t, err := time.Parse(time.RFC3339, fromS)
		if err != nil {
			msgs = append(msgs, "valid_from must be an RFC 3339 date-time with a time zone, e.g. 2026-08-12T04:00:00+00:00.")
			dateErr = true
		}
		from = t
	}
	if untilS != "" {
		t, err := time.Parse(time.RFC3339, untilS)
		if err != nil {
			msgs = append(msgs, "valid_until must be an RFC 3339 date-time with a time zone.")
			dateErr = true
		}
		until = &t
	}
	switch {
	case dateErr:
	case fromS == "" && untilS != "":
		msgs = append(msgs, "valid_from is required when valid_until is set.")
	case fromS != "":
		if err := checkWindow(from, until, parent, "row"); err != nil {
			msgs = append(msgs, strings.TrimPrefix(err.Error(), "row.")+".")
		}
	}
	return msgs
}

// importErrorResult turns an import failure into a tool error, surfacing
// BigCommerce's per-row 422 details and the one-import-at-a-time 429.
func importErrorResult(err error) *mcp.CallToolResult {
	var apiErr *bigcommerce.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == 422 {
		var body struct {
			Title  string `json:"title"`
			Errors struct {
				Rows            []importRowError `json:"rows"`
				ErrorsTruncated bool             `json:"errors_truncated"`
			} `json:"errors"`
		}
		if json.Unmarshal(apiErr.Body, &body) == nil && len(body.Errors.Rows) > 0 {
			rows := body.Errors.Rows
			if len(rows) > maxImportErrorsReported {
				rows = rows[:maxImportErrorsReported]
			}
			return shared.ToolErrorJSON(map[string]any{
				"status":           "rejected",
				"message":          "BigCommerce rejected the import; no codes were created. " + body.Title,
				"errors":           rows,
				"errors_truncated": body.Errors.ErrorsTruncated,
			})
		}
	}
	if strings.Contains(err.Error(), "429") {
		return shared.ToolError("import failed: %v — another coupon code import is probably still running for this store; "+
			"check marketing/promotions/latest_task and retry once it has completed or failed", err)
	}
	return shared.ToolError("import failed: %v", err)
}
