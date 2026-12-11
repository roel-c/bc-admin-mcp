package catalog_test

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"go.uber.org/mock/gomock"
)

const crossListPath = "catalog/pricelists/records/upsert_cross_list"

func crossRow(list int, variant int, price float64) map[string]any {
	return map[string]any{"price_list_id": float64(list), "variant_id": float64(variant), "currency": "USD", "price": price}
}

func (s *PriceListsToolsSuite) TestCrossListPreviewSummarizesListsAndWarns() {
	s.mockBC.EXPECT().
		ListPriceLists(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, p bigcommerce.PriceListListParams) ([]bigcommerce.PriceList, error) {
			s.Equal([]int{11, 12, 77}, p.IDs, "one lookup for every distinct target list, sorted")
			return []bigcommerce.PriceList{
				{ID: 11, Name: "Wholesale", Active: true},
				{ID: 12, Name: "Retail", Active: false},
			}, nil
		}).
		Times(1)

	res, err := s.callTool(crossListPath, map[string]any{
		"records": []any{
			crossRow(12, 5, 2),
			crossRow(11, 5, 1),
			crossRow(77, 5, 3),
			crossRow(11, 6, 1),
			map[string]any{"price_list_id": float64(11), "variant_id": float64(5), "currency": "usd", "price": float64(9)}, // repeats row 1
			crossRow(11, 7, 1),
		},
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("pending_confirmation", data["status"])
	s.Equal(float64(6), data["record_count"])

	lists := data["price_lists"].([]any)
	s.Require().Len(lists, 3)
	s.Equal(map[string]any{"price_list_id": float64(11), "name": "Wholesale", "active": true, "record_count": float64(4)}, lists[0])
	s.Equal(false, lists[1].(map[string]any)["active"])
	s.Equal(map[string]any{"price_list_id": float64(77), "record_count": float64(1), "found": false}, lists[2])

	warnings := data["warnings"].([]any)
	s.Require().Len(warnings, 2)
	s.Contains(warnings[0], "[77] not found")
	s.Contains(warnings[1], "rows [4]", "currency is normalized, so USD and usd collide")

	s.Len(data["sample"], 5)
	first := data["sample"].([]any)[0].(map[string]any)
	s.Equal(float64(12), first["price_list_id"], "rows are flattened: price_list_id sits beside the record fields")
	s.Equal(float64(5), first["variant_id"])
}

func (s *PriceListsToolsSuite) TestCrossListPreviewSurvivesLookupFailure() {
	s.mockBC.EXPECT().ListPriceLists(gomock.Any(), gomock.Any()).Return(nil, context.DeadlineExceeded)
	res, err := s.callTool(crossListPath, map[string]any{"records": []any{crossRow(11, 5, 1)}})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Contains(data["warnings"].([]any)[0], "could not verify")
	s.Equal(map[string]any{"price_list_id": float64(11), "record_count": float64(1)}, data["price_lists"].([]any)[0])
}

func (s *PriceListsToolsSuite) TestCrossListConfirmedSendsOnePut() {
	s.mockBC.EXPECT().
		UpsertPriceListRecordsBatch(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, rows []bigcommerce.PriceListRecordBatchUpsert) error {
			s.Require().Len(rows, 2)
			s.Equal(11, rows[0].PriceListID)
			s.Equal(5, rows[0].VariantID)
			s.Equal("usd", rows[0].Currency)
			s.Equal(12, rows[1].PriceListID)
			s.Equal("SKU-1", rows[1].SKU)
			s.Equal(2.5, *rows[1].SalePrice)
			return nil
		}).
		Times(1)

	res, err := s.callTool(crossListPath, map[string]any{
		"records": []any{
			crossRow(11, 5, 1),
			map[string]any{"price_list_id": float64(12), "sku": "SKU-1", "currency": "usd", "sale_price": float64(2.5)},
		},
		"confirmed": true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("completed", data["status"])
	s.Equal(float64(2), data["record_count"])
	s.Equal(float64(2), data["price_list_count"])
}

// Shape taken from a live 422 (2026-12-09): row errors keyed "<index>.<field>",
// meta.saved_records, valid rows written.
func (s *PriceListsToolsSuite) TestCrossListReportsPartialFailureWithPriceList() {
	body := `{"status":422,"title":"Bulk operation has failed","errors":{"2.price_list_id":"The price list associated with this record does not exist.","1.price":"The price must be at least zero."},"meta":{"saved_records":1}}`
	s.mockBC.EXPECT().
		UpsertPriceListRecordsBatch(gomock.Any(), gomock.Any()).
		Return(&bigcommerce.APIError{StatusCode: 422, Body: []byte(body)})

	res, err := s.callTool(crossListPath, map[string]any{
		"records":   []any{crossRow(11, 5, 1), crossRow(12, 6, -1), crossRow(99, 7, 1)},
		"confirmed": true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("partial_success", data["status"])
	s.Equal(float64(1), data["saved_count"])
	s.Equal(float64(2), data["failed_count"])
	s.Equal(float64(3), data["price_list_count"])
	failed := data["failed"].([]any)
	s.Require().Len(failed, 2)
	s.Equal(map[string]any{
		"index": float64(1), "price_list_id": float64(12), "variant_id": float64(6), "currency": "usd",
		"field": "price", "error": "The price must be at least zero.",
	}, failed[0])
	s.Equal(float64(99), failed[1].(map[string]any)["price_list_id"])
}

func (s *PriceListsToolsSuite) TestCrossListValidation() {
	tooMany := make([]any, bigcommerce.MaxPriceListRecordBatchRows+1)
	for i := range tooMany {
		tooMany[i] = crossRow(11, i+1, 1)
	}
	cases := map[string]any{
		"empty":             []any{},
		"not an array":      "x",
		"no price_list_id":  []any{map[string]any{"variant_id": float64(5), "currency": "usd", "price": float64(1)}},
		"bad price_list_id": []any{map[string]any{"price_list_id": float64(-1), "variant_id": float64(5), "currency": "usd", "price": float64(1)}},
		"variant and sku":   []any{map[string]any{"price_list_id": float64(1), "variant_id": float64(5), "sku": "A", "currency": "usd", "price": float64(1)}},
		"no currency":       []any{map[string]any{"price_list_id": float64(1), "variant_id": float64(5), "price": float64(1)}},
		"no price fields":   []any{map[string]any{"price_list_id": float64(1), "variant_id": float64(5), "currency": "usd"}},
		"over the limit":    tooMany,
	}
	for name, records := range cases {
		res, err := s.callTool(crossListPath, map[string]any{"records": records, "confirmed": true})
		s.NoError(err, name)
		s.True(res.IsError, name)
	}
}

func (s *PriceListsToolsSuite) TestUpsertRecordsRejectsVariantAndSKU() {
	res, err := s.callTool("catalog/pricelists/records/upsert", map[string]any{
		"price_list_id": float64(9),
		"records":       []any{map[string]any{"variant_id": float64(5), "sku": "A", "currency": "usd", "price": float64(1)}},
	})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(res.Content[0].(mcp.TextContent).Text, "not both")
}
