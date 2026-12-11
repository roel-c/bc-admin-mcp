package catalog

import (
	"context"
	"fmt"
	"sort"
	"strconv"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/middleware"
)

// maxReportedDuplicateRows bounds the duplicate-row warning in a preview.
const maxReportedDuplicateRows = 10

func (p *PriceLists) registerCrossListUpsertTool(reg *discovery.Registry) {
	maxRows := strconv.Itoa(bigcommerce.MaxPriceListRecordBatchRows)
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "catalog/pricelists/records/upsert_cross_list",
		Tier:    middleware.TierR2,
		Summary: "Upsert records across several price lists in one call",
		Description: "PUT /v3/pricelists/records. Each row names its own price_list_id. High-risk pricing write; " +
			"preview first then confirmed=true. For rows in one list, catalog/pricelists/records/upsert is equivalent.",
		Tool: mcp.NewTool("catalog_pricelists_records_upsert_cross_list",
			mcp.WithDescription(
				"Upsert price list records that span several price lists. Max "+maxRows+" rows per call (the API limit). "+
					"Each row: price_list_id, variant_id or sku (not both), currency, and at least one of price, sale_price, "+
					"retail_price, map_price, bulk_pricing_tiers. A row that creates a new record must include price; "+
					"an existing record can be updated with sale_price etc. alone. "+
					"Not atomic: valid rows are saved even when others fail (including rows for an unknown price list), "+
					"and a failure lists the failed rows by index. BigCommerce allows one such request per store at a time. "+
					"Preview then confirmed=true.",
			),
			mcp.WithArray("records",
				mcp.Description("Rows [{price_list_id, variant_id|sku, currency, price?, sale_price?, retail_price?, map_price?, bulk_pricing_tiers?}]."),
				mcp.Items(map[string]any{"type": "object"}),
				mcp.Required(),
			),
			mcp.WithBoolean("confirmed", mcp.Description("Set true after reviewing preview.")),
		),
		Handler: p.handleUpsertPriceListRecordsCrossList,
	})
}

func (p *PriceLists) handleUpsertPriceListRecordsCrossList(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	records, err := parseCrossListRecordRows(request.GetArguments()["records"])
	if err != nil {
		return toolError("%s", err.Error()), nil
	}

	counts := map[int]int{}
	for _, r := range records {
		counts[r.PriceListID]++
	}
	ids := make([]int, 0, len(counts))
	for id := range counts {
		ids = append(ids, id)
	}
	sort.Ints(ids)

	if !middleware.IsConfirmed(request) {
		return toolJSON(p.crossListUpsertPreview(ctx, records, ids, counts))
	}

	if err := p.bc.UpsertPriceListRecordsBatch(ctx, records); err != nil {
		if failure, ok := bigcommerce.ParsePartialBulkFailure(err); ok {
			out := bulkRecordFailureResult(len(records), func(i int) map[string]any {
				ref := recordRef(records[i].PriceListRecordUpsert)
				ref["price_list_id"] = records[i].PriceListID
				return ref
			}, failure)
			out["price_list_count"] = len(ids)
			return toolJSON(out)
		}
		return toolError("upsert price list records across lists: %v", err), nil
	}
	return toolJSON(map[string]any{
		"status":           "completed",
		"record_count":     len(records),
		"price_list_count": len(ids),
		"message":          "Price list records upsert completed.",
	})
}

// crossListUpsertPreview summarizes the write per target list (one lookup for
// every list), flags rows for lists that do not exist and duplicate rows, and
// shows a short sample.
func (p *PriceLists) crossListUpsertPreview(ctx context.Context, records []bigcommerce.PriceListRecordBatchUpsert, ids []int, counts map[int]int) map[string]any {
	warnings := []string{}
	lists := make([]map[string]any, 0, len(ids))

	found, lookupErr := p.bc.ListPriceLists(ctx, bigcommerce.PriceListListParams{IDs: ids})
	if lookupErr != nil {
		warnings = append(warnings, fmt.Sprintf("could not verify the target price lists: %v", lookupErr))
		for _, id := range ids {
			lists = append(lists, map[string]any{"price_list_id": id, "record_count": counts[id]})
		}
	} else {
		byID := make(map[int]bigcommerce.PriceList, len(found))
		for _, l := range found {
			byID[l.ID] = l
		}
		var missing []int
		for _, id := range ids {
			l, ok := byID[id]
			if !ok {
				missing = append(missing, id)
				lists = append(lists, map[string]any{"price_list_id": id, "record_count": counts[id], "found": false})
				continue
			}
			lists = append(lists, map[string]any{"price_list_id": id, "name": l.Name, "active": l.Active, "record_count": counts[id]})
		}
		if len(missing) > 0 {
			warnings = append(warnings, fmt.Sprintf(
				"price list(s) %v not found: their rows will fail while the other rows are saved", missing))
		}
	}

	if dups := duplicateRecordRows(records); len(dups) > 0 {
		shown := dups
		if len(shown) > maxReportedDuplicateRows {
			shown = shown[:maxReportedDuplicateRows]
		}
		msg := fmt.Sprintf("%d row(s) repeat an earlier row's price list, variant/sku and currency (rows %v", len(dups), shown)
		if len(dups) > len(shown) {
			msg += ", …"
		}
		warnings = append(warnings, msg+"); BigCommerce accepts duplicates without saying which value is kept, so send each record once")
	}

	sample := make([]bigcommerce.PriceListRecordBatchUpsert, 0, priceListPreviewSampleRows)
	for i := 0; i < len(records) && i < priceListPreviewSampleRows; i++ {
		sample = append(sample, records[i])
	}
	return map[string]any{
		"status":       "pending_confirmation",
		"record_count": len(records),
		"price_lists":  lists,
		"sample":       sample,
		"warnings":     warnings,
		"message":      "Will upsert price list records across the price lists above. Pass confirmed=true to execute.",
	}
}

// duplicateRecordRows returns the indices of rows that repeat an earlier row's
// (price_list_id, variant_id|sku, currency).
func duplicateRecordRows(records []bigcommerce.PriceListRecordBatchUpsert) []int {
	type key struct {
		list, variant int
		sku, currency string
	}
	seen := make(map[key]bool, len(records))
	var dups []int
	for i, r := range records {
		k := key{r.PriceListID, r.VariantID, r.SKU, r.Currency}
		if seen[k] {
			dups = append(dups, i)
			continue
		}
		seen[k] = true
	}
	return dups
}

func parseCrossListRecordRows(v any) ([]bigcommerce.PriceListRecordBatchUpsert, error) {
	raw, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("records must be an array of objects")
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("records must contain at least one row")
	}
	if len(raw) > bigcommerce.MaxPriceListRecordBatchRows {
		return nil, fmt.Errorf("records: maximum %d rows per call", bigcommerce.MaxPriceListRecordBatchRows)
	}
	out := make([]bigcommerce.PriceListRecordBatchUpsert, 0, len(raw))
	for i, item := range raw {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("records[%d] must be an object", i)
		}
		idRaw, ok := obj["price_list_id"]
		if !ok {
			return nil, fmt.Errorf("records[%d].price_list_id is required", i)
		}
		listID, err := numericPositiveInt(idRaw, fmt.Sprintf("records[%d].price_list_id", i))
		if err != nil {
			return nil, err
		}
		row, err := parsePriceListRecordRow(obj, i)
		if err != nil {
			return nil, err
		}
		out = append(out, bigcommerce.PriceListRecordBatchUpsert{PriceListID: listID, PriceListRecordUpsert: row})
	}
	return out, nil
}
