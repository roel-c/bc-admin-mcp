package catalog_test

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"go.uber.org/mock/gomock"
)

func fptr(v float64) *float64 { return &v }

func pp(v float64) *bigcommerce.PricingPrice {
	return &bigcommerce.PricingPrice{AsEntered: v, TaxExclusive: v, TaxInclusive: v}
}

func rec(variantID int, price float64) bigcommerce.PriceListRecord {
	return bigcommerce.PriceListRecord{VariantID: variantID, Currency: "usd", Price: fptr(price), CalculatedPrice: fptr(price)}
}

func (s *PriceListsToolsSuite) expectVariants(ids ...int) {
	vs := make([]bigcommerce.Variant, 0, len(ids))
	for _, id := range ids {
		vs = append(vs, bigcommerce.Variant{ID: id, ProductID: 1000 + id, SKU: "SKU-" + string(rune('A'+id))})
	}
	s.mockBC.EXPECT().SearchVariants(gomock.Any(), gomock.Any()).Return(vs, nil)
}

func (s *PriceListsToolsSuite) expectPricing(prices map[int]float64, check func(bigcommerce.PricingProductsRequest)) {
	s.mockBC.EXPECT().
		GetPricingProducts(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, req bigcommerce.PricingProductsRequest) ([]bigcommerce.PricingProduct, error) {
			if check != nil {
				check(req)
			}
			var out []bigcommerce.PricingProduct
			for _, it := range req.Items {
				if v, ok := prices[it.VariantID]; ok {
					out = append(out, bigcommerce.PricingProduct{ProductID: it.ProductID, VariantID: it.VariantID, CalculatedPrice: pp(v), Price: pp(v)})
				}
			}
			return out, nil
		})
}

func (s *PriceListsToolsSuite) expectRecords(listID int, rows ...bigcommerce.PriceListRecord) {
	s.mockBC.EXPECT().
		ListPriceListRecords(gomock.Any(), listID, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ int, p bigcommerce.PriceListRecordListParams) ([]bigcommerce.PriceListRecord, error) {
			s.Equal("usd", p.Currency)
			return rows, nil
		})
}

func (s *PriceListsToolsSuite) expectStore(assignments []bigcommerce.PriceListAssignment, lists []bigcommerce.PriceList) {
	s.mockBC.EXPECT().ListPriceListAssignments(gomock.Any(), gomock.Any()).Return(assignments, nil)
	s.mockBC.EXPECT().ListPriceLists(gomock.Any(), gomock.Any()).Return(lists, nil)
}

func layersOf(ids ...int) []bigcommerce.PriceListLayer {
	out := make([]bigcommerce.PriceListLayer, 0, len(ids))
	for _, id := range ids {
		out = append(out, bigcommerce.PriceListLayer{PriceListID: id})
	}
	return out
}

func (s *PriceListsToolsSuite) resolve(args map[string]any) map[string]any {
	res, err := s.callTool("catalog/pricelists/resolve", args)
	s.NoError(err)
	s.False(res.IsError, func() string {
		if res != nil && len(res.Content) > 0 {
			return res.Content[0].(mcp.TextContent).Text
		}
		return ""
	}())
	return s.parseJSON(res)
}

func variantRow(data map[string]any, id int) map[string]any {
	for _, v := range data["variants"].([]any) {
		m := v.(map[string]any)
		if m["variant_id"] == float64(id) {
			return m
		}
	}
	return nil
}

func (s *PriceListsToolsSuite) TestResolveAttributesPrimaryLayersAndCatalog() {
	s.expectVariants(1, 2, 3, 4)
	s.expectPricing(map[int]float64{1: 189, 2: 15.9, 3: 198.66, 4: 26.74}, func(r bigcommerce.PricingProductsRequest) {
		s.Equal("USD", r.CurrencyCode)
		s.Equal(100, r.ChannelID)
		s.Equal(38, r.CustomerGroupID)
		s.Len(r.Items, 4)
	})
	s.expectStore(
		[]bigcommerce.PriceListAssignment{
			{ID: 9, PriceListID: 15, CustomerGroupID: 38, ChannelID: 100},
			{ID: 10, PriceListID: 15, CustomerGroupID: 17}, // other group: must not match
		},
		[]bigcommerce.PriceList{
			{ID: 15, Name: "Primary", Active: true, Layers: layersOf(13, 12, 11)},
			{ID: 13, Name: "Lib 3", Active: true},
			{ID: 12, Name: "Lib 2", Active: false}, // inactive layer: skipped, never queried
			{ID: 11, Name: "Lib 1", Active: true},
		},
	)
	s.expectRecords(15, rec(1, 189))
	s.expectRecords(13, rec(1, 195.79), rec(2, 15.9))
	s.expectRecords(11, rec(2, 16.49), rec(3, 198.66))

	data := s.resolve(map[string]any{
		"variant_ids":       []any{float64(1), float64(2), float64(3), float64(4)},
		"currency_code":     "usd",
		"channel_id":        float64(100),
		"customer_group_id": float64(38),
	})

	v1 := variantRow(data, 1)
	s.Equal(float64(189), v1["price"], "price is a scalar as-entered value")
	s.NotContains(v1, "price_tax", "tax split is omitted when exclusive == inclusive")
	s.NotContains(data, "notes", "static explanations live in the tool description, not every response")
	s.Equal("primary", v1["source"].(map[string]any)["type"])
	s.Equal("confirmed", v1["attribution"])

	v2 := variantRow(data, 2)
	src := v2["source"].(map[string]any)
	s.Equal("layer", src["type"])
	s.Equal(float64(13), src["price_list_id"])
	s.Equal(float64(1), src["layer_position"])

	v3 := variantRow(data, 3)
	src = v3["source"].(map[string]any)
	s.Equal(float64(11), src["price_list_id"])
	s.Equal(float64(3), src["layer_position"], "configured position, as the update preview reports it; inactive 12 keeps slot 2")

	v4 := variantRow(data, 4)
	s.Equal("catalog", v4["source"].(map[string]any)["type"])
	s.Equal("inferred", v4["attribution"])

	cands := data["candidates"].([]any)
	s.Require().Len(cands, 1, "assignment for group 17 must not match")
	chain := cands[0].(map[string]any)["evaluated_chain"].([]any)
	s.Require().Len(chain, 3, "primary + two active layers")
	s.Equal(float64(3), chain[2].(map[string]any)["layer_position"], "evaluated_chain uses configured positions too")
	s.NotNil(data["warnings"], "warnings must serialize as [] not null")
	s.Empty(data["warnings"])
}

func (s *PriceListsToolsSuite) TestResolveOverlappingAssignmentsPicksCandidateMatchingPricingAPI() {
	s.expectVariants(1)
	s.expectPricing(map[int]float64{1: 7.5}, nil)
	s.expectStore(
		[]bigcommerce.PriceListAssignment{
			{ID: 1, PriceListID: 20, CustomerGroupID: 38},                 // group only
			{ID: 2, PriceListID: 15, CustomerGroupID: 38, ChannelID: 100}, // most specific
		},
		[]bigcommerce.PriceList{
			{ID: 15, Name: "Group+Channel", Active: true},
			{ID: 20, Name: "Group only", Active: true},
		},
	)
	s.expectRecords(15, rec(1, 9.99))
	s.expectRecords(20, rec(1, 7.5))

	data := s.resolve(map[string]any{
		"variant_ids": []any{float64(1)}, "currency_code": "USD",
		"channel_id": float64(100), "customer_group_id": float64(38),
	})
	cands := data["candidates"].([]any)
	s.Equal(float64(15), cands[0].(map[string]any)["primary_price_list_id"], "most specific assignment is listed first")

	v := variantRow(data, 1)
	s.Equal(float64(20), v["source"].(map[string]any)["price_list_id"])
	s.Equal("confirmed", v["attribution"])
	s.Len(v["simulated"], 2)
	s.Contains(data["warnings"].([]any)[0], "does not document their precedence")
}

func (s *PriceListsToolsSuite) TestResolveFlagsMismatch() {
	s.expectVariants(1)
	s.expectPricing(map[int]float64{1: 8.0}, nil)
	s.expectStore(
		[]bigcommerce.PriceListAssignment{{ID: 1, PriceListID: 15, CustomerGroupID: 38}},
		[]bigcommerce.PriceList{{ID: 15, Name: "P", Active: true}},
	)
	s.expectRecords(15, rec(1, 9.99))

	data := s.resolve(map[string]any{"variant_ids": []any{float64(1)}, "currency_code": "USD", "channel_id": float64(100), "customer_group_id": float64(38)})
	v := variantRow(data, 1)
	s.Equal("mismatch", v["attribution"])
	s.Contains(v["note"], "9.99")
	s.Contains(v["note"], "8.00")
}

func (s *PriceListsToolsSuite) TestResolveNoMatchingAssignmentIsCatalog() {
	s.expectVariants(1)
	s.expectPricing(map[int]float64{1: 26.74}, nil)
	s.expectStore(
		[]bigcommerce.PriceListAssignment{{ID: 1, PriceListID: 15, CustomerGroupID: 38}},
		[]bigcommerce.PriceList{{ID: 15, Name: "P", Active: true}},
	)

	// Guest shopper: no customer_group_id, so the group-38 assignment does not match.
	data := s.resolve(map[string]any{"variant_ids": []any{float64(1)}, "currency_code": "USD", "channel_id": float64(100)})
	v := variantRow(data, 1)
	s.Equal("catalog", v["source"].(map[string]any)["type"])
	s.Equal("inferred", v["attribution"])
	s.Contains(data["warnings"].([]any)[0], "no price list assignment matches")
}

func (s *PriceListsToolsSuite) TestResolveInactivePrimaryEvaluatesNoLayers() {
	s.expectVariants(1)
	s.expectPricing(map[int]float64{1: 26.74}, nil)
	s.expectStore(
		[]bigcommerce.PriceListAssignment{{ID: 1, PriceListID: 15, CustomerGroupID: 38}},
		[]bigcommerce.PriceList{
			{ID: 15, Name: "P", Active: false, Layers: layersOf(13)},
			{ID: 13, Name: "Lib", Active: true},
		},
	) // no ListPriceListRecords expected: nothing is evaluated

	data := s.resolve(map[string]any{"variant_ids": []any{float64(1)}, "currency_code": "USD", "channel_id": float64(100), "customer_group_id": float64(38)})
	s.Equal("catalog", variantRow(data, 1)["source"].(map[string]any)["type"])
	s.Contains(data["warnings"].([]any)[0], "inactive")
}

func (s *PriceListsToolsSuite) TestResolveValidation() {
	cases := map[string]struct {
		args map[string]any
		want string
	}{
		"no variants": {map[string]any{"currency_code": "USD"}, "variant_ids is required"},
		"no currency": {map[string]any{"variant_ids": []any{float64(1)}}, "currency_code is required"},
		"too many":    {map[string]any{"currency_code": "USD", "variant_ids": manyIDs(26)}, "maximum 25"},
		"bad variant": {map[string]any{"currency_code": "USD", "variant_ids": []any{float64(-1)}}, "must be positive"},
		"bad channel": {map[string]any{"currency_code": "USD", "variant_ids": []any{float64(1)}, "channel_id": "x"}, "must be a number"},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			res, err := s.callTool("catalog/pricelists/resolve", tc.args)
			s.NoError(err)
			s.True(res.IsError)
			s.Contains(res.Content[0].(mcp.TextContent).Text, tc.want)
		})
	}
}

func (s *PriceListsToolsSuite) TestResolveUnknownVariantErrors() {
	s.expectVariants(1)
	res, err := s.callTool("catalog/pricelists/resolve", map[string]any{
		"variant_ids": []any{float64(1), float64(2)}, "currency_code": "USD", "channel_id": float64(100),
	})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(res.Content[0].(mcp.TextContent).Text, "not found: [2]")
}

func manyIDs(n int) []any {
	out := make([]any, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, float64(i))
	}
	return out
}

func (s *PriceListsToolsSuite) TestResolveIgnoresNestedLayersAndWarns() {
	s.expectVariants(1)
	s.expectPricing(map[int]float64{1: 20.61}, nil) // catalog price: platform ignores nested layers
	s.expectStore(
		[]bigcommerce.PriceListAssignment{{ID: 1, PriceListID: 15, CustomerGroupID: 38}},
		[]bigcommerce.PriceList{
			{ID: 15, Name: "P", Active: true, Layers: layersOf(13)},
			{ID: 13, Name: "A", Active: true, Layers: layersOf(12)}, // A has its own layer C=12
			{ID: 12, Name: "C", Active: true},
		},
	)
	s.expectRecords(15)
	s.expectRecords(13) // list 12 is a nested layer: never queried

	data := s.resolve(map[string]any{"variant_ids": []any{float64(1)}, "currency_code": "USD", "channel_id": float64(100), "customer_group_id": float64(38)})
	v := variantRow(data, 1)
	s.Equal("catalog", v["source"].(map[string]any)["type"])
	s.Contains(data["warnings"].([]any)[0], "ignores (nested layers are not evaluated)")
}
