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
