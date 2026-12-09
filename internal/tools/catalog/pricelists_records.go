package catalog

import (
	"fmt"
	"strings"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
)

const maxReportedRowErrors = 10

// describeRecordUpsertFailure turns a partial bulk failure into a message that
// says what was and was not written. BigCommerce does not roll bulk upserts
// back, so a retry must resend only the failed rows.
func describeRecordUpsertFailure(sent int, records []bigcommerce.PriceListRecordUpsert, f *bigcommerce.PartialBulkFailure) string {
	var b strings.Builder
	b.WriteString("upsert price list records failed partway; BigCommerce does not roll back bulk upserts.")
	if f.SavedRecords >= 0 {
		fmt.Fprintf(&b, " %d of %d rows were saved.", f.SavedRecords, sent)
	}
	if len(f.RowErrors) == 0 {
		return b.String()
	}
	b.WriteString(" Failed rows:")
	for i, e := range f.RowErrors {
		if i == maxReportedRowErrors {
			fmt.Fprintf(&b, " ... and %d more.", len(f.RowErrors)-maxReportedRowErrors)
			break
		}
		switch {
		case e.Index >= 0 && e.Index < len(records):
			r := records[e.Index]
			fmt.Fprintf(&b, " records[%d] (%s, currency=%s): %s: %s;", e.Index, rowRef(r), r.Currency, e.Field, e.Message)
		case e.Index >= 0:
			fmt.Fprintf(&b, " records[%d]: %s: %s;", e.Index, e.Field, e.Message)
		default:
			fmt.Fprintf(&b, " %s: %s;", e.Field, e.Message)
		}
	}
	b.WriteString(" Fix these and resend only the failed rows.")
	return b.String()
}

func rowRef(r bigcommerce.PriceListRecordUpsert) string {
	if r.VariantID != 0 {
		return fmt.Sprintf("variant_id=%d", r.VariantID)
	}
	return fmt.Sprintf("sku=%s", r.SKU)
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
