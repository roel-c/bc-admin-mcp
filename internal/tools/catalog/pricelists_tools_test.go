package catalog_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/tools/catalog"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
)

type PriceListsToolsSuite struct {
	suite.Suite
	ctrl   *gomock.Controller
	mockBC *MockBigCommerceAPI
	tools  *catalog.PriceLists
	reg    *discovery.Registry
}

func TestPriceListsToolsSuite(t *testing.T) {
	suite.Run(t, new(PriceListsToolsSuite))
}

func (s *PriceListsToolsSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.mockBC = NewMockBigCommerceAPI(s.ctrl)
	s.tools = catalog.NewPriceLists(s.mockBC)
	s.reg = discovery.NewRegistry()
	s.reg.RegisterCategory("catalog", "Catalog")
	s.reg.RegisterCategory("catalog/pricelists", "Price lists")
	s.reg.RegisterCategory("catalog/pricelists/records", "Price list records")
	s.reg.RegisterCategory("catalog/pricelists/assignments", "Price list assignments")
	s.tools.RegisterTools(s.reg)
}

func (s *PriceListsToolsSuite) TearDownTest() {
	s.ctrl.Finish()
}

func (s *PriceListsToolsSuite) callTool(path string, args map[string]any) (*mcp.CallToolResult, error) {
	def := s.reg.GetTool(path)
	s.Require().NotNil(def)
	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: path, Arguments: args},
	}
	return def.Handler(context.Background(), req)
}

func (s *PriceListsToolsSuite) parseJSON(result *mcp.CallToolResult) map[string]any {
	s.Require().NotNil(result)
	s.Require().NotEmpty(result.Content)
	text := result.Content[0].(mcp.TextContent).Text
	var data map[string]any
	s.Require().NoError(json.Unmarshal([]byte(text), &data))
	return data
}

func (s *PriceListsToolsSuite) TestListPriceListsPassesFilters() {
	s.mockBC.EXPECT().
		ListPriceLists(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, p bigcommerce.PriceListListParams) ([]bigcommerce.PriceList, error) {
			s.Equal("whole", p.NameLike)
			s.Equal(2, p.Page)
			s.Equal(25, p.Limit)
			return []bigcommerce.PriceList{{ID: 7, Name: "Wholesale", Active: true}}, nil
		})

	res, err := s.callTool("catalog/pricelists/list", map[string]any{
		"name_like": "whole",
		"page":      float64(2),
		"limit":     float64(25),
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal(float64(1), data["total"])
}

func (s *PriceListsToolsSuite) TestCreatePriceListPreview() {
	res, err := s.callTool("catalog/pricelists/create", map[string]any{
		"name": "B2B List",
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("pending_confirmation", data["status"])
}

func (s *PriceListsToolsSuite) TestCreatePriceListConfirmed() {
	s.mockBC.EXPECT().
		CreatePriceList(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, payload bigcommerce.PriceListCreate) (*bigcommerce.PriceList, error) {
			s.Equal("B2B List", payload.Name)
			s.NotNil(payload.Active)
			s.Equal(true, *payload.Active)
			return &bigcommerce.PriceList{ID: 3, Name: payload.Name, Active: true}, nil
		})

	res, err := s.callTool("catalog/pricelists/create", map[string]any{
		"name":      "B2B List",
		"active":    true,
		"confirmed": true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("completed", data["status"])
}

func (s *PriceListsToolsSuite) TestListPriceListsRejectsPageAndCursorMix() {
	res, err := s.callTool("catalog/pricelists/list", map[string]any{
		"page":   float64(1),
		"before": "cursor_1",
	})
	s.NoError(err)
	s.True(res.IsError)
	text := res.Content[0].(mcp.TextContent).Text
	s.Contains(text, "page cannot be combined")
}

func (s *PriceListsToolsSuite) TestUpsertRecordsRejectsFractionalVariantID() {
	res, err := s.callTool("catalog/pricelists/records/upsert", map[string]any{
		"price_list_id": float64(9),
		"records": []any{
			map[string]any{
				"variant_id": float64(12.7),
				"currency":   "usd",
				"price":      float64(19.99),
			},
		},
	})
	s.NoError(err)
	s.True(res.IsError)
	text := res.Content[0].(mcp.TextContent).Text
	s.Contains(text, "variant_id must be an integer")
}

func (s *PriceListsToolsSuite) TestRecordsListRejectsPageAndCursorMix() {
	res, err := s.callTool("catalog/pricelists/records/list", map[string]any{
		"price_list_id": float64(5),
		"page":          float64(2),
		"after":         "cursor_2",
	})
	s.NoError(err)
	s.True(res.IsError)
	text := res.Content[0].(mcp.TextContent).Text
	s.Contains(text, "page cannot be combined")
}

func (s *PriceListsToolsSuite) TestDeleteRecordsRequiresSelector() {
	res, err := s.callTool("catalog/pricelists/records/delete", map[string]any{
		"price_list_id": float64(10),
	})
	s.NoError(err)
	s.True(res.IsError)
	text := res.Content[0].(mcp.TextContent).Text
	s.Contains(text, "at least one of variant_ids (variant_id:in) or skus (sku:in) is required")
}

func upsertRows(n int) []any {
	records := make([]any, 0, n)
	for i := 1; i <= n; i++ {
		records = append(records, map[string]any{
			"variant_id": float64(i),
			"currency":   "usd",
			"price":      float64(9.99),
		})
	}
	return records
}

func (s *PriceListsToolsSuite) TestDeleteRecordsAcceptsAPIArgumentNames() {
	s.mockBC.EXPECT().
		DeletePriceListRecords(gomock.Any(), 10, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ int, p bigcommerce.PriceListRecordDeleteParams) error {
			s.Equal([]int{5, 6}, p.VariantIDs)
			s.Equal([]string{"A-1", "B-2"}, p.SKUs)
			s.Equal("usd", p.Currency)
			return nil
		})

	res, err := s.callTool("catalog/pricelists/records/delete", map[string]any{
		"price_list_id": float64(10),
		"variant_id:in": []any{float64(5), float64(6)},
		"sku:in":        []any{"A-1", "B-2"},
		"currency":      "usd",
		"confirmed":     true,
	})
	s.NoError(err)
	s.False(res.IsError)
	s.Equal("completed", s.parseJSON(res)["status"])
}

func (s *PriceListsToolsSuite) TestDeleteRecordsAPIAliasPreviewShowsSelectors() {
	res, err := s.callTool("catalog/pricelists/records/delete", map[string]any{
		"price_list_id": float64(10),
		"variant_id:in": []any{float64(5)},
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("pending_confirmation", data["status"])
	sel := data["selectors"].(map[string]any)
	s.Equal([]any{float64(5)}, sel["variant_ids"])
	s.NotContains(sel, "skus", "unused selectors are omitted, not shown as null")
	s.Equal("all", sel["currency"], "no currency filter deletes the records in every currency")
}

func (s *PriceListsToolsSuite) TestDeleteRecordsRejectsBothFormsOfASelector() {
	for name, args := range map[string]map[string]any{
		"variants": {"variant_ids": []any{float64(1)}, "variant_id:in": []any{float64(2)}},
		"skus":     {"skus": []any{"A"}, "sku:in": []any{"B"}},
	} {
		s.Run(name, func() {
			args["price_list_id"] = float64(10)
			res, err := s.callTool("catalog/pricelists/records/delete", args)
			s.NoError(err)
			s.True(res.IsError)
			s.Contains(res.Content[0].(mcp.TextContent).Text, "not both")
		})
	}
}

func (s *PriceListsToolsSuite) TestDeleteRecordsAliasErrorsNameTheAliasUsed() {
	res, err := s.callTool("catalog/pricelists/records/delete", map[string]any{
		"price_list_id": float64(10),
		"variant_id:in": []any{float64(-3)},
	})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(res.Content[0].(mcp.TextContent).Text, "variant_id:in[0]")
}

func (s *PriceListsToolsSuite) TestUpsertRecordsCap() {
	res, err := s.callTool("catalog/pricelists/records/upsert", map[string]any{
		"price_list_id": float64(9),
		"records":       upsertRows(1001),
	})
	s.NoError(err)
	s.True(res.IsError)
	text := res.Content[0].(mcp.TextContent).Text
	s.Contains(text, "maximum 1000 rows")
}

func (s *PriceListsToolsSuite) TestUpsertRecordsAcceptsUpToAPILimit() {
	res, err := s.callTool("catalog/pricelists/records/upsert", map[string]any{
		"price_list_id": float64(9),
		"records":       upsertRows(1000),
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("pending_confirmation", data["status"])
	s.Equal(float64(1000), data["record_count"])
}

func (s *PriceListsToolsSuite) TestUpsertRecordsReportsPartialFailure() {
	body := `{"status":422,"title":"Bulk operation has failed","errors":{"1.variant_id":"The variant with id ` + "`99`" + ` does not exist."},"meta":{"saved_records":2}}`
	s.mockBC.EXPECT().
		UpsertPriceListRecords(gomock.Any(), 9, gomock.Any()).
		Return(&bigcommerce.APIError{StatusCode: 422, Body: []byte(body)})

	res, err := s.callTool("catalog/pricelists/records/upsert", map[string]any{
		"price_list_id": float64(9),
		"records": []any{
			map[string]any{"variant_id": float64(5), "currency": "usd", "price": float64(1)},
			map[string]any{"variant_id": float64(99), "currency": "usd", "price": float64(2)},
			map[string]any{"variant_id": float64(6), "currency": "usd", "price": float64(3)},
		},
		"confirmed": true,
	})
	s.NoError(err)
	s.False(res.IsError, "partial results follow the repo's partial_success convention, not a tool error")
	data := s.parseJSON(res)
	s.Equal("partial_success", data["status"])
	s.Equal(float64(2), data["saved_count"])
	s.Equal(float64(1), data["failed_count"])
	s.Equal(float64(3), data["record_count"])
	failed := data["failed"].([]any)
	s.Require().Len(failed, 1)
	row := failed[0].(map[string]any)
	s.Equal(float64(1), row["index"])
	s.Equal(float64(99), row["variant_id"])
	s.Equal("usd", row["currency"])
	s.Equal("variant_id", row["field"])
	s.Contains(row["error"], "does not exist")
	s.Contains(data["message"], "does not roll back")
}

func (s *PriceListsToolsSuite) TestUpsertRecordsFailureBoundsEchoedErrors() {
	errs := map[string]string{}
	for i := 0; i < 40; i++ {
		errs[fmt.Sprintf("%d.price", i)] = strings.Repeat("x", 500)
	}
	raw, _ := json.Marshal(map[string]any{"errors": errs, "meta": map[string]any{"saved_records": 0}})
	s.mockBC.EXPECT().
		UpsertPriceListRecords(gomock.Any(), 9, gomock.Any()).
		Return(&bigcommerce.APIError{StatusCode: 422, Body: raw})

	res, err := s.callTool("catalog/pricelists/records/upsert", map[string]any{
		"price_list_id": float64(9),
		"records":       upsertRows(40),
		"confirmed":     true,
	})
	s.NoError(err)
	data := s.parseJSON(res)
	s.Equal("failed", data["status"])
	s.Equal(float64(0), data["saved_count"])
	s.Equal(float64(40), data["failed_count"])
	s.Len(data["failed"], 25)
	s.Equal(float64(15), data["failed_truncated"])
	msg := data["failed"].([]any)[0].(map[string]any)["error"].(string)
	s.LessOrEqual(len([]rune(msg)), 201)
}

func (s *PriceListsToolsSuite) TestUpsertRecordsPlainErrorStaysPlain() {
	s.mockBC.EXPECT().
		UpsertPriceListRecords(gomock.Any(), 9, gomock.Any()).
		Return(&bigcommerce.APIError{StatusCode: 413, Body: []byte(`{"status":413,"title":"The request payload is too large."}`)})

	res, err := s.callTool("catalog/pricelists/records/upsert", map[string]any{
		"price_list_id": float64(9),
		"records":       upsertRows(2),
		"confirmed":     true,
	})
	s.NoError(err)
	s.True(res.IsError)
	text := res.Content[0].(mcp.TextContent).Text
	s.Contains(text, "upsert price list records:")
	s.NotContains(text, "rows were saved")
}

func (s *PriceListsToolsSuite) TestCreateAssignmentsBatchCap() {
	rows := make([]any, 0, 26)
	for i := 1; i <= 26; i++ {
		rows = append(rows, map[string]any{
			"price_list_id":     float64(3),
			"customer_group_id": float64(i),
		})
	}

	res, err := s.callTool("catalog/pricelists/assignments/create_batch", map[string]any{
		"assignments": rows,
	})
	s.NoError(err)
	s.True(res.IsError)
	text := res.Content[0].(mcp.TextContent).Text
	s.Contains(text, "maximum 25 rows")
}

func (s *PriceListsToolsSuite) TestAssignmentsListRejectsPageAndCursorMix() {
	res, err := s.callTool("catalog/pricelists/assignments/list", map[string]any{
		"page":  float64(1),
		"after": "cursor_abc",
	})
	s.NoError(err)
	s.True(res.IsError)
	text := res.Content[0].(mcp.TextContent).Text
	s.Contains(text, "page cannot be combined")
}

func (s *PriceListsToolsSuite) TestDeleteAssignmentsRequiresFilter() {
	res, err := s.callTool("catalog/pricelists/assignments/delete", map[string]any{})
	s.NoError(err)
	s.True(res.IsError)
	text := res.Content[0].(mcp.TextContent).Text
	s.Contains(text, "at least one filter is required")
}

func (s *PriceListsToolsSuite) TestUpsertAssignmentConfirmed() {
	s.mockBC.EXPECT().
		UpsertPriceListAssignment(gomock.Any(), 5, bigcommerce.PriceListAssignmentUpsert{
			CustomerGroupID: 7,
			ChannelID:       2,
		}).
		Return(&bigcommerce.PriceListAssignment{
			ID:              99,
			PriceListID:     5,
			CustomerGroupID: 7,
			ChannelID:       2,
		}, nil)

	res, err := s.callTool("catalog/pricelists/assignments/upsert", map[string]any{
		"price_list_id":     float64(5),
		"customer_group_id": float64(7),
		"channel_id":        float64(2),
		"confirmed":         true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("completed", data["status"])
}

func (s *PriceListsToolsSuite) layerLists(ids ...int) []bigcommerce.PriceList {
	out := make([]bigcommerce.PriceList, 0, len(ids))
	for _, id := range ids {
		out = append(out, bigcommerce.PriceList{ID: id, Name: "List", Active: true, Layers: []bigcommerce.PriceListLayer{}})
	}
	return out
}

// expectAllLists serves the single ListPriceLists call a layered update
// preview makes: every list, used both to describe the layers and to check
// whether the list being edited is itself a layer elsewhere.
func (s *PriceListsToolsSuite) expectAllLists(all []bigcommerce.PriceList) {
	s.mockBC.EXPECT().
		ListPriceLists(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, p bigcommerce.PriceListListParams) ([]bigcommerce.PriceList, error) {
			s.Empty(p.IDs, "a layered preview fetches every list once")
			return all, nil
		}).
		Times(1)
}

func layerObjs(ids ...int) []any {
	out := make([]any, 0, len(ids))
	for _, id := range ids {
		out = append(out, map[string]any{"price_list_id": float64(id)})
	}
	return out
}

func (s *PriceListsToolsSuite) TestCreateWithLayersPreviewWarnsOnInactiveLayer() {
	lists := s.layerLists(11, 12)
	lists[1].Active = false
	s.mockBC.EXPECT().
		ListPriceLists(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, p bigcommerce.PriceListListParams) ([]bigcommerce.PriceList, error) {
			s.Equal([]int{12, 11}, p.IDs)
			return lists, nil // returned out of order on purpose
		})

	res, err := s.callTool("catalog/pricelists/create", map[string]any{
		"name":   "Primary",
		"layers": layerObjs(12, 11),
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("pending_confirmation", data["status"])
	s.Equal([]any{float64(12), float64(11)}, data["would_create"].(map[string]any)["layers"])

	details := data["layer_details"].([]any)
	s.Require().Len(details, 2)
	s.Equal(float64(12), details[0].(map[string]any)["price_list_id"], "details follow layer order")
	s.Equal(float64(1), details[0].(map[string]any)["position"])
	s.Contains(data["warnings"].([]any)[0], "layer 12")
	s.Contains(data["warnings"].([]any)[0], "inactive")
}

func (s *PriceListsToolsSuite) TestCreateWithLayersConfirmedPassesLayersInOrder() {
	s.mockBC.EXPECT().ListPriceLists(gomock.Any(), gomock.Any()).Return(s.layerLists(13, 12), nil)
	s.mockBC.EXPECT().
		CreatePriceList(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, payload bigcommerce.PriceListCreate) (*bigcommerce.PriceList, error) {
			s.Equal([]bigcommerce.PriceListLayer{{PriceListID: 13}, {PriceListID: 12}}, payload.Layers)
			return &bigcommerce.PriceList{ID: 20, Name: payload.Name, Active: true, Layers: payload.Layers}, nil
		})

	res, err := s.callTool("catalog/pricelists/create", map[string]any{
		"name":      "Primary",
		"layers":    []any{float64(13), map[string]any{"price_list_id": float64(12)}}, // bare id and object forms
		"confirmed": true,
	})
	s.NoError(err)
	s.False(res.IsError)
	s.Equal("completed", s.parseJSON(res)["status"])
}

func (s *PriceListsToolsSuite) TestCreateLayersValidation() {
	cases := map[string]struct {
		layers any
		want   string
	}{
		"more than five": {layerObjs(1, 2, 3, 4, 5, 6), "at most 5 layers"},
		"duplicate":      {layerObjs(3, 3), "duplicate price list id 3"},
		"null":           {nil, "must not be null"},
		"not an array":   {"11", "must be an array"},
		"missing id":     {[]any{map[string]any{}}, "price_list_id is required"},
		"fractional":     {[]any{float64(1.5)}, "must be an integer"},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			res, err := s.callTool("catalog/pricelists/create", map[string]any{"name": "P", "layers": tc.layers})
			s.NoError(err)
			s.True(res.IsError)
			s.Contains(res.Content[0].(mcp.TextContent).Text, tc.want)
		})
	}
}

func (s *PriceListsToolsSuite) TestCreateLayersRejectsMissingLayerList() {
	s.mockBC.EXPECT().ListPriceLists(gomock.Any(), gomock.Any()).Return(s.layerLists(11), nil)
	res, err := s.callTool("catalog/pricelists/create", map[string]any{"name": "P", "layers": layerObjs(11, 999)})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(res.Content[0].(mcp.TextContent).Text, "not found: [999]")
}

func (s *PriceListsToolsSuite) TestUpdateLayersOnlyPreviewShowsReorderDiff() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 24).Return(&bigcommerce.PriceList{
		ID: 24, Name: "Primary", Active: true,
		Layers: []bigcommerce.PriceListLayer{{PriceListID: 11}, {PriceListID: 12}},
	}, nil)
	s.expectAllLists(s.layerLists(11, 12))

	res, err := s.callTool("catalog/pricelists/update", map[string]any{
		"price_list_id": float64(24),
		"layers":        layerObjs(12, 11),
	})
	s.NoError(err)
	s.False(res.IsError, "a layers-only update must be allowed")
	data := s.parseJSON(res)
	s.Equal("pending_confirmation", data["status"])
	change := data["layers_change"].(map[string]any)
	s.Equal([]any{float64(11), float64(12)}, change["before"])
	s.Equal([]any{float64(12), float64(11)}, change["after"])
	s.Equal(true, change["reordered"])
	s.Equal(false, change["unchanged"])
	s.Empty(change["added"])
	s.Empty(change["removed"])
}

func (s *PriceListsToolsSuite) TestUpdateReplacingWithSubsetWarnsAboutRemovedLayers() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 24).Return(&bigcommerce.PriceList{
		ID: 24, Name: "Primary", Active: true,
		Layers: []bigcommerce.PriceListLayer{{PriceListID: 11}, {PriceListID: 12}, {PriceListID: 13}},
	}, nil)
	s.expectAllLists(s.layerLists(12))

	res, err := s.callTool("catalog/pricelists/update", map[string]any{
		"price_list_id": float64(24),
		"layers":        layerObjs(12),
	})
	s.NoError(err)
	data := s.parseJSON(res)
	change := data["layers_change"].(map[string]any)
	s.Equal([]any{float64(11), float64(13)}, change["removed"])
	s.Contains(data["warnings"].([]any)[0], "will be removed")
}

func (s *PriceListsToolsSuite) TestUpdateLayersConfirmedSendsReplacement() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 24).Return(&bigcommerce.PriceList{ID: 24, Name: "Primary", Active: true}, nil)
	s.mockBC.EXPECT().ListPriceLists(gomock.Any(), gomock.Any()).Return(s.layerLists(13, 12), nil)
	s.mockBC.EXPECT().
		UpdatePriceList(gomock.Any(), 24, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ int, payload bigcommerce.PriceListUpdate) (*bigcommerce.PriceList, error) {
			s.Nil(payload.Name)
			s.Nil(payload.Active)
			s.Require().NotNil(payload.Layers)
			s.Equal([]bigcommerce.PriceListLayer{{PriceListID: 13}, {PriceListID: 12}}, *payload.Layers)
			return &bigcommerce.PriceList{ID: 24, Layers: *payload.Layers}, nil
		})

	res, err := s.callTool("catalog/pricelists/update", map[string]any{
		"price_list_id": float64(24),
		"layers":        layerObjs(13, 12),
		"confirmed":     true,
	})
	s.NoError(err)
	s.False(res.IsError)
}

func (s *PriceListsToolsSuite) TestUpdateEmptyLayersClearsWithoutLookup() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 24).Return(&bigcommerce.PriceList{
		ID: 24, Name: "Primary", Active: true, Layers: []bigcommerce.PriceListLayer{{PriceListID: 11}},
	}, nil)
	s.mockBC.EXPECT().
		UpdatePriceList(gomock.Any(), 24, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ int, payload bigcommerce.PriceListUpdate) (*bigcommerce.PriceList, error) {
			s.Require().NotNil(payload.Layers, "[] must be sent, not omitted")
			s.Empty(*payload.Layers)
			raw, err := json.Marshal(payload)
			s.NoError(err)
			s.JSONEq(`{"layers":[]}`, string(raw))
			return &bigcommerce.PriceList{ID: 24, Layers: []bigcommerce.PriceListLayer{}}, nil
		})

	res, err := s.callTool("catalog/pricelists/update", map[string]any{
		"price_list_id": float64(24),
		"layers":        []any{},
		"confirmed":     true,
	})
	s.NoError(err)
	s.False(res.IsError)
}

func (s *PriceListsToolsSuite) TestUpdateOmittedLayersLeavesThemOut() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 24).Return(&bigcommerce.PriceList{
		ID: 24, Name: "Primary", Active: true, Layers: []bigcommerce.PriceListLayer{{PriceListID: 11}},
	}, nil)
	s.mockBC.EXPECT().
		UpdatePriceList(gomock.Any(), 24, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ int, payload bigcommerce.PriceListUpdate) (*bigcommerce.PriceList, error) {
			s.Nil(payload.Layers, "omitted layers must not be sent")
			raw, err := json.Marshal(payload)
			s.NoError(err)
			s.JSONEq(`{"name":"Renamed"}`, string(raw))
			return &bigcommerce.PriceList{ID: 24, Name: "Renamed"}, nil
		})

	res, err := s.callTool("catalog/pricelists/update", map[string]any{
		"price_list_id": float64(24),
		"name":          "Renamed",
		"confirmed":     true,
	})
	s.NoError(err)
	s.False(res.IsError)
}

func (s *PriceListsToolsSuite) TestUpdateLayersRejectsNullAndSelfReference() {
	for name, tc := range map[string]struct {
		layers any
		want   string
	}{
		"null": {nil, "must not be null"},
		"self": {layerObjs(24), "cannot be a layer of itself"},
	} {
		s.Run(name, func() {
			s.mockBC.EXPECT().GetPriceList(gomock.Any(), 24).Return(&bigcommerce.PriceList{ID: 24, Active: true}, nil)
			res, err := s.callTool("catalog/pricelists/update", map[string]any{
				"price_list_id": float64(24),
				"layers":        tc.layers,
			})
			s.NoError(err)
			s.True(res.IsError)
			s.Contains(res.Content[0].(mcp.TextContent).Text, tc.want)
		})
	}
}

func (s *PriceListsToolsSuite) TestUpdateWithNoFieldsMentionsLayers() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 24).Return(&bigcommerce.PriceList{ID: 24, Active: true}, nil)
	res, err := s.callTool("catalog/pricelists/update", map[string]any{"price_list_id": float64(24)})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(res.Content[0].(mcp.TextContent).Text, "name, active, or layers")
}

func (s *PriceListsToolsSuite) TestUpdateDeactivatingLayeredPrimaryWarns() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 24).Return(&bigcommerce.PriceList{
		ID: 24, Name: "Primary", Active: true, Layers: []bigcommerce.PriceListLayer{{PriceListID: 11}},
	}, nil)
	res, err := s.callTool("catalog/pricelists/update", map[string]any{
		"price_list_id": float64(24),
		"active":        false,
	})
	s.NoError(err)
	data := s.parseJSON(res)
	s.Contains(data["warnings"].([]any)[0], "none of its layers are evaluated")
}

func (s *PriceListsToolsSuite) TestDeletePreviewListsPriceListsUsingItAsLayer() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 11).Return(&bigcommerce.PriceList{ID: 11, Name: "Lib 1", Active: true}, nil)
	s.mockBC.EXPECT().ListPriceLists(gomock.Any(), gomock.Any()).Return([]bigcommerce.PriceList{
		{ID: 11, Name: "Lib 1", Active: true},
		{ID: 15, Name: "Overrides", Active: true, Layers: []bigcommerce.PriceListLayer{{PriceListID: 13}, {PriceListID: 11}}},
		{ID: 16, Name: "Other", Active: true, Layers: []bigcommerce.PriceListLayer{{PriceListID: 13}}},
	}, nil)

	res, err := s.callTool("catalog/pricelists/delete", map[string]any{"price_list_id": float64(11)})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("pending_confirmation", data["status"])
	usedBy := data["used_as_layer_by"].([]any)
	s.Require().Len(usedBy, 1)
	s.Equal(float64(15), usedBy[0].(map[string]any)["id"])
	s.Contains(data["warning"], "silently removes")
}

func (s *PriceListsToolsSuite) TestDeletePreviewWithoutLayerUsersHasNoWarning() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 11).Return(&bigcommerce.PriceList{ID: 11, Name: "Lib 1", Active: true}, nil)
	s.mockBC.EXPECT().ListPriceLists(gomock.Any(), gomock.Any()).Return(s.layerLists(11, 12), nil)

	res, err := s.callTool("catalog/pricelists/delete", map[string]any{"price_list_id": float64(11)})
	s.NoError(err)
	data := s.parseJSON(res)
	s.NotContains(data, "used_as_layer_by")
	s.NotContains(data, "warning")
}

func (s *PriceListsToolsSuite) TestUpdateWarnsWhenLayerHasItsOwnLayers() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 24).Return(&bigcommerce.PriceList{ID: 24, Name: "Primary", Active: true}, nil)
	inner := s.layerLists(11)
	inner[0].Layers = layersOf(99)
	s.expectAllLists(inner)

	res, err := s.callTool("catalog/pricelists/update", map[string]any{
		"price_list_id": float64(24),
		"layers":        layerObjs(11),
	})
	s.NoError(err)
	data := s.parseJSON(res)
	s.Contains(data["warnings"].([]any)[0], "nested layers are NOT evaluated")
}

func (s *PriceListsToolsSuite) TestUpdateWarnsWhenListIsItselfUsedAsLayer() {
	s.mockBC.EXPECT().GetPriceList(gomock.Any(), 11).Return(&bigcommerce.PriceList{ID: 11, Name: "Lib 1", Active: true}, nil)
	all := []bigcommerce.PriceList{
		{ID: 11, Name: "Lib 1", Active: true},
		{ID: 15, Name: "Primary", Active: true, Layers: layersOf(11)},
		{ID: 12, Name: "Lib 2", Active: true},
	}
	s.expectAllLists(all)

	res, err := s.callTool("catalog/pricelists/update", map[string]any{
		"price_list_id": float64(11),
		"layers":        layerObjs(12),
	})
	s.NoError(err)
	data := s.parseJSON(res)
	warning := data["warnings"].([]any)[0].(string)
	s.Contains(warning, "itself a layer of price list(s) [15]")
	s.Contains(warning, "will be ignored")
}
