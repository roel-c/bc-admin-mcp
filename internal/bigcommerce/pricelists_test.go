package bigcommerce

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestListPriceListsSinglePageWhenPageProvided(t *testing.T) {
	callCount := 0
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		callCount++
		require.Equal(t, "/stores/hash/v3/pricelists", req.URL.Path)
		q := req.URL.Query()
		require.Equal(t, "2", q.Get("page"))
		require.Equal(t, "20", q.Get("limit"))
		require.Equal(t, "Wholesale", q.Get("name"))

		body := `{"data":[{"id":3,"name":"Wholesale","active":true}],"meta":{"pagination":{"current_page":2,"total_pages":4}}}`
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     http.Header{},
		}, nil
	}))

	rows, err := c.ListPriceLists(context.Background(), PriceListListParams{
		Name:  "Wholesale",
		Page:  2,
		Limit: 20,
	})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, 3, rows[0].ID)
	require.Equal(t, 1, callCount, "single-page list should perform exactly one GET")
}

func TestListPriceListAssignmentsAutoPaginatesWithoutExplicitPagination(t *testing.T) {
	callCount := 0
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		callCount++
		require.Equal(t, "/stores/hash/v3/pricelists/assignments", req.URL.Path)
		q := req.URL.Query()
		require.Equal(t, "7", q.Get("price_list_id"))
		require.NotEmpty(t, q.Get("page"))
		require.NotEmpty(t, q.Get("limit"))

		switch q.Get("page") {
		case "1":
			body := `{"data":[{"id":11,"price_list_id":7,"customer_group_id":3,"channel_id":1}],"meta":{"pagination":{"current_page":1,"total_pages":2}}}`
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     http.Header{},
			}, nil
		case "2":
			body := `{"data":[{"id":12,"price_list_id":7,"customer_group_id":4,"channel_id":1}],"meta":{"pagination":{"current_page":2,"total_pages":2}}}`
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     http.Header{},
			}, nil
		default:
			t.Fatalf("unexpected page query: %q", q.Get("page"))
			return nil, nil
		}
	}))

	rows, err := c.ListPriceListAssignments(context.Background(), PriceListAssignmentListParams{
		PriceListID: 7,
	})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, 11, rows[0].ID)
	require.Equal(t, 12, rows[1].ID)
	require.Equal(t, 2, callCount, "auto-pagination should fetch all pages")
}

func TestListPriceListRecordsSinglePageWhenCursorProvided(t *testing.T) {
	callCount := 0
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		callCount++
		require.Equal(t, "/stores/hash/v3/pricelists/5/records", req.URL.Path)
		q := req.URL.Query()
		require.Equal(t, "cursor_abc", q.Get("after"))
		require.Equal(t, "25", q.Get("limit"))
		require.Equal(t, "usd", q.Get("currency"))

		body := `{"data":[{"price_list_id":5,"variant_id":1001,"currency":"usd","price":9.99}],"meta":{"cursor_pagination":{"count":1}}}`
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     http.Header{},
		}, nil
	}))

	rows, err := c.ListPriceListRecords(context.Background(), 5, PriceListRecordListParams{
		After:    "cursor_abc",
		Limit:    25,
		Currency: "usd",
	})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, 1001, rows[0].VariantID)
	require.Equal(t, 1, callCount, "cursor pagination should perform exactly one GET")
}

func TestDeletePriceListAssignmentsRequiresFilter(t *testing.T) {
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected HTTP call: %s %s", req.Method, req.URL.String())
		return nil, nil
	}))

	err := c.DeletePriceListAssignments(context.Background(), PriceListAssignmentDeleteParams{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "at least one assignment filter is required")
}

func TestPriceListUpdateLayersThreeStatesMarshal(t *testing.T) {
	empty := []PriceListLayer{}
	set := []PriceListLayer{{PriceListID: 13}, {PriceListID: 12}}
	name := "x"

	cases := map[string]struct {
		in   PriceListUpdate
		want string
	}{
		"omitted":     {PriceListUpdate{Name: &name}, `{"name":"x"}`},
		"clear":       {PriceListUpdate{Layers: &empty}, `{"layers":[]}`},
		"replace":     {PriceListUpdate{Layers: &set}, `{"layers":[{"price_list_id":13},{"price_list_id":12}]}`},
		"create-omit": {PriceListUpdate{}, `{}`},
	}
	for label, tc := range cases {
		raw, err := json.Marshal(tc.in)
		require.NoError(t, err, label)
		require.JSONEq(t, tc.want, string(raw), label)
	}
}

func TestPriceListDecodeKeepsLayersAndNormalizesMissing(t *testing.T) {
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.Path {
		case "/stores/hash/v3/pricelists/15":
			body = `{"data":{"id":15,"name":"Primary","active":true,"layers":[{"price_list_id":13},{"price_list_id":12}]},"meta":{}}`
		default:
			body = `{"data":{"id":13,"name":"Lib 3","active":true},"meta":{}}` // API omitted layers
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	}))

	primary, err := c.GetPriceList(context.Background(), 15)
	require.NoError(t, err)
	require.Equal(t, []PriceListLayer{{PriceListID: 13}, {PriceListID: 12}}, primary.Layers)

	plain, err := c.GetPriceList(context.Background(), 13)
	require.NoError(t, err)
	require.NotNil(t, plain.Layers)
	out, err := json.Marshal(plain)
	require.NoError(t, err)
	require.Contains(t, string(out), `"layers":[]`)
}

func TestUpdatePriceListSendsLayersBody(t *testing.T) {
	var got string
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPut, req.Method)
		b, _ := io.ReadAll(req.Body)
		got = string(b)
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(`{"data":{"id":24,"name":"P","active":true,"layers":[]},"meta":{}}`)),
			Header:     http.Header{},
		}, nil
	}))

	empty := []PriceListLayer{}
	out, err := c.UpdatePriceList(context.Background(), 24, PriceListUpdate{Layers: &empty})
	require.NoError(t, err)
	require.JSONEq(t, `{"layers":[]}`, got)
	require.Empty(t, out.Layers)
}

func TestParsePartialBulkFailure(t *testing.T) {
	body := `{"status":422,"title":"Bulk operation has failed","errors":{"12.variant_id":"b","2.price":"a","oops":"c"},"meta":{"saved_records":2}}`
	f, ok := ParsePartialBulkFailure(fmt.Errorf("wrapped: %w", &APIError{StatusCode: 422, Body: []byte(body)}))
	require.True(t, ok)
	require.Equal(t, 2, f.SavedRecords)
	require.Equal(t, []BulkRowError{
		{Index: -1, Field: "oops", Message: "c"},
		{Index: 2, Field: "price", Message: "a"},
		{Index: 12, Field: "variant_id", Message: "b"},
	}, f.RowErrors, "sorted by index; numeric index split from field")

	_, ok = ParsePartialBulkFailure(&APIError{StatusCode: 413, Body: []byte(`{"title":"too large","errors":{}}`)})
	require.False(t, ok, "no saved_records and no row errors")

	_, ok = ParsePartialBulkFailure(fmt.Errorf("network down"))
	require.False(t, ok)

	f, ok = ParsePartialBulkFailure(&APIError{StatusCode: 422, Body: []byte(`{"errors":{},"meta":{"saved_records":0}}`)})
	require.True(t, ok)
	require.Equal(t, 0, f.SavedRecords, "saved_records 0 is a real answer, not unknown")
}

func TestUpsertPriceListRecordsBatchSendsFlatRowsToCrossListPath(t *testing.T) {
	calls := 0
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, http.MethodPut, req.Method)
		require.Equal(t, "/stores/hash/v3/pricelists/records", req.URL.Path)
		raw, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.JSONEq(t,
			`[{"price_list_id":11,"variant_id":5,"currency":"usd","price":1.5},{"price_list_id":12,"sku":"A","currency":"usd","sale_price":2}]`,
			string(raw), "the embedded record fields are flattened beside price_list_id")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":{},"meta":{}}`)), Header: http.Header{}}, nil
	}))

	p, sp := 1.5, 2.0
	err := c.UpsertPriceListRecordsBatch(context.Background(), []PriceListRecordBatchUpsert{
		{PriceListID: 11, PriceListRecordUpsert: PriceListRecordUpsert{VariantID: 5, Currency: "usd", Price: &p}},
		{PriceListID: 12, PriceListRecordUpsert: PriceListRecordUpsert{SKU: "A", Currency: "usd", SalePrice: &sp}},
	})
	require.NoError(t, err)
	require.Equal(t, 1, calls)
}

func TestUpsertPriceListRecordsBatchRejectsEmpty(t *testing.T) {
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected HTTP call: %s %s", req.Method, req.URL.String())
		return nil, nil
	}))
	require.Error(t, c.UpsertPriceListRecordsBatch(context.Background(), nil))
}

func TestSearchVariantsPageRequestsOnePage(t *testing.T) {
	calls := 0
	c := newTestPromotionsClient(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "/stores/hash/v3/catalog/variants", req.URL.Path)
		q := req.URL.Query()
		require.Equal(t, "3", q.Get("page"))
		require.Equal(t, "2", q.Get("limit"))
		require.Equal(t, "10,11", q.Get("product_id:in"))
		body := `{"data":[{"id":5,"product_id":10}],"meta":{"pagination":{"total":898,"count":1,"per_page":2,"current_page":3,"total_pages":449}}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	}))

	vs, pg, err := c.SearchVariantsPage(context.Background(), map[string]string{"product_id:in": "10,11"}, 3, 2)
	require.NoError(t, err)
	require.Len(t, vs, 1)
	require.Equal(t, 898, pg.Total)
	require.Equal(t, 449, pg.TotalPages)
	require.Equal(t, 1, calls, "one page, never the whole catalog")
}
