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

// recordUpsertFailureResult shapes a failed per-list bulk upsert like the
// repo's other bulk handlers (status partial_success / failed, counts,
// failed[] by index).
func recordUpsertFailureResult(priceListID int, records []bigcommerce.PriceListRecordUpsert, f *bigcommerce.PartialBulkFailure) map[string]any {
	out := bulkRecordFailureResult(len(records), func(i int) map[string]any {
		return recordRef(records[i])
	}, f)
	out["price_list_id"] = priceListID
	return out
}

// bulkRecordFailureResult builds the failure result for any non-atomic
// records upsert. BigCommerce does not roll these back, so rows outside
// failed[] were written and a retry must resend only the failed rows. ref
// returns the identifying fields of row i (i is always < count).
func bulkRecordFailureResult(count int, ref func(i int) map[string]any, f *bigcommerce.PartialBulkFailure) map[string]any {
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
			if e.Index < count {
				for k, v := range ref(e.Index) {
					row[k] = v
				}
			}
		}
		failed = append(failed, row)
	}

	out := map[string]any{
		"record_count": count,
		"failed_count": len(failedIdx),
		"failed":       failed,
		"message":      "BigCommerce does not roll back bulk upserts: rows not listed in failed were written. Fix the failed rows and resend only those.",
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
		out["message"] = "BigCommerce did not report how many rows were saved, and it does not roll back bulk upserts: re-read the records before resending."
	}
	return out
}

// recordRef is a record's identifying fields for failure and warning output.
func recordRef(r bigcommerce.PriceListRecordUpsert) map[string]any {
	ref := map[string]any{"currency": r.Currency}
	if r.VariantID != 0 {
		ref["variant_id"] = r.VariantID
	} else {
		ref["sku"] = r.SKU
	}
	return ref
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
