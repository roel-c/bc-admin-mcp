package catalog

import (
	"fmt"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
)

const (
	// Bound what a failed bulk upsert echoes back: up to 1000 rows can fail,
	// and BigCommerce's per-row messages are third-party text.
	maxReportedRowErrors   = 25
	maxRowErrorMessageRune = 200
)

// recordUpsertFailureResult shapes a failed bulk upsert like the repo's other
// bulk handlers (status partial_success / failed, counts, failed[] by index).
// BigCommerce does not roll bulk upserts back, so rows outside failed[] were
// written and a retry must resend only the failed rows.
func recordUpsertFailureResult(priceListID int, records []bigcommerce.PriceListRecordUpsert, f *bigcommerce.PartialBulkFailure) map[string]any {
	failedIdx := map[int]bool{}
	failed := make([]map[string]any, 0, min(len(f.RowErrors), maxReportedRowErrors))
	for _, e := range f.RowErrors {
		if e.Index >= 0 {
			failedIdx[e.Index] = true
		}
		if len(failed) == maxReportedRowErrors {
			continue
		}
		row := map[string]any{"field": e.Field, "error": truncateRunes(e.Message, maxRowErrorMessageRune)}
		if e.Index >= 0 {
			row["index"] = e.Index
			if e.Index < len(records) {
				r := records[e.Index]
				if r.VariantID != 0 {
					row["variant_id"] = r.VariantID
				} else {
					row["sku"] = r.SKU
				}
				row["currency"] = r.Currency
			}
		}
		failed = append(failed, row)
	}

	out := map[string]any{
		"price_list_id": priceListID,
		"record_count":  len(records),
		"failed_count":  len(failedIdx),
		"failed":        failed,
		"message":       "BigCommerce does not roll back bulk upserts: rows not listed in failed were written. Fix the failed rows and resend only those.",
	}
	if n := len(f.RowErrors) - len(failed); n > 0 {
		out["failed_truncated"] = n
	}
	switch {
	case f.SavedRecords > 0:
		out["status"] = "partial_success"
		out["saved_count"] = f.SavedRecords
	case f.SavedRecords == 0:
		out["status"] = "failed"
		out["saved_count"] = 0
	default:
		out["status"] = "failed"
		out["saved_count"] = nil
		out["message"] = "BigCommerce did not report how many rows were saved, and it does not roll back bulk upserts: re-read the list's records before resending."
	}
	return out
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// selectorKey picks which of a selector's two argument names the caller used:
// the tool's own name or the BigCommerce API's (e.g. variant_ids vs
// variant_id:in). The API names are accepted but deliberately not declared in
// the tool schema: no tool in this repo declares colon-named properties, and
// clients that expose tool schemas natively can reject ':' in property names.
// They are documented in the tool description instead. Sending both forms of a
// selector is rejected: on a delete, silently merging two lists would be a
// surprise.
func selectorKey(args map[string]any, name, apiName string) (string, error) {
	hasName, hasAPI := args[name] != nil, args[apiName] != nil
	switch {
	case hasName && hasAPI:
		return "", fmt.Errorf("provide either %s or %s, not both", name, apiName)
	case hasAPI:
		return apiName, nil
	default:
		return name, nil
	}
}
