package bigcommerce_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/stretchr/testify/require"
)

type b2bCapture struct {
	method string
	url    string
	body   string
}

func newCapturingB2BClient(t *testing.T, status int, respBody string, got *b2bCapture) *bigcommerce.B2BClient {
	t.Helper()
	hc := &http.Client{Transport: securityRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		got.method = req.Method
		got.url = req.URL.String()
		if req.Body != nil {
			b, _ := io.ReadAll(req.Body)
			got.body = string(b)
		}
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(respBody)),
		}, nil
	})}
	c := bigcommerce.NewB2BClientWithHTTPClient("hash", "token", 1, slog.New(slog.NewTextHandler(io.Discard, nil)), hc)
	t.Cleanup(c.Close)
	return c
}

func TestListB2BOrdersSendsFiltersAndReadsOnePage(t *testing.T) {
	var got b2bCapture
	c := newCapturingB2BClient(t, 200,
		`{"code":200,"data":[{"bcOrderId":101,"companyId":"7"},{"bcOrderId":102}],"meta":{"pagination":{"totalCount":9,"offset":0,"limit":2}}}`,
		&got)

	page, err := c.ListB2BOrders(context.Background(), bigcommerce.B2BOrderListParams{
		CompanyID: 7, MinCreated: 1700000000, SortBy: "createdAt", OrderBy: "ASC",
		ShowExtra: true, ChannelIDs: []int{1, 2}, Limit: 2, Offset: 0,
	})
	require.NoError(t, err)
	require.Equal(t, http.MethodGet, got.method)
	for _, want := range []string{
		"/orders?", "companyId=7", "minCreated=1700000000", "sortBy=createdAt", "orderBy=ASC",
		"showExtra=true", "channelIds%5B%5D=1", "channelIds%5B%5D=2", "limit=2", "offset=0",
	} {
		require.Contains(t, got.url, want)
	}
	require.NotContains(t, got.url, "bcOrderId")
	require.Len(t, page.Orders, 2)
	require.Equal(t, 9, page.TotalCount)
}

func TestListB2BOrdersEmptyData(t *testing.T) {
	var got b2bCapture
	c := newCapturingB2BClient(t, 200, `{"code":200,"data":null,"meta":{"pagination":{"totalCount":0}}}`, &got)
	page, err := c.ListB2BOrders(context.Background(), bigcommerce.B2BOrderListParams{Limit: 50})
	require.NoError(t, err)
	require.Empty(t, page.Orders)
	require.NotNil(t, page.Orders)
}

func TestBulkUpdateB2BCompaniesBody(t *testing.T) {
	var got b2bCapture
	c := newCapturingB2BClient(t, 200, `{"code":200,"data":[{"companyId":42}],"meta":{"message":"SUCCESS"}}`, &got)
	group := 0
	data, err := c.BulkUpdateB2BCompanies(context.Background(), []bigcommerce.B2BCompanyBulkUpdateItem{
		{CompanyID: 42, B2BCompanyUpdate: bigcommerce.B2BCompanyUpdate{CompanyName: "Acme", CustomerGroupID: &group}},
	})
	require.NoError(t, err)
	require.Equal(t, http.MethodPut, got.method)
	require.True(t, strings.HasSuffix(got.url, "/companies/bulk"), got.url)

	var sent []map[string]any
	require.NoError(t, json.Unmarshal([]byte(got.body), &sent))
	require.Equal(t, []map[string]any{{"companyId": float64(42), "companyName": "Acme", "customerGroupId": float64(0)}}, sent)
	require.Equal(t, []any{map[string]any{"companyId": float64(42)}}, data)
}

func TestB2BBatchSizeLimits(t *testing.T) {
	var got b2bCapture
	c := newCapturingB2BClient(t, 200, `{}`, &got)
	_, err := c.BulkCreateB2BAddresses(context.Background(), nil)
	require.ErrorContains(t, err, "no addresses")
	_, err = c.BulkUpdateB2BCompanies(context.Background(), make([]bigcommerce.B2BCompanyBulkUpdateItem, 11))
	require.ErrorContains(t, err, "at most 10")
	require.Empty(t, got.method, "nothing should be sent")
}

func TestBulkCreateB2BAddressesPosts(t *testing.T) {
	var got b2bCapture
	c := newCapturingB2BClient(t, 200, `{"code":200,"data":{}}`, &got)
	_, err := c.BulkCreateB2BAddresses(context.Background(), []bigcommerce.B2BAddressCreate{{CompanyID: 1, AddressLine1: "1 Main", City: "Austin", Country: "United States", CountryCode: "US"}})
	require.NoError(t, err)
	require.Equal(t, http.MethodPost, got.method)
	require.True(t, strings.HasSuffix(got.url, "/addresses/bulk"), got.url)
	require.Contains(t, got.body, `"countryCode":"US"`)
}

func TestSendB2BQuoteEmailBody(t *testing.T) {
	var got b2bCapture
	c := newCapturingB2BClient(t, 200, `{"code":200,"data":{},"meta":{"message":"SUCCESS"}}`, &got)
	err := c.SendB2BQuoteEmail(context.Background(), bigcommerce.B2BQuoteEmail{
		QuoteID: "7", Email: "buyer@example.com", WithAttach: false, EmailTemplate: "Simple",
	})
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(got.url, "/rfq/emails"), got.url)
	var sent map[string]any
	require.NoError(t, json.Unmarshal([]byte(got.body), &sent))
	require.Equal(t, map[string]any{"quoteId": "7", "email": "buyer@example.com", "withAttach": false, "emailTemplate": "Simple"}, sent)
}
