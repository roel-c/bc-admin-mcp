package b2b_test

import (
	"context"
	"errors"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"go.uber.org/mock/gomock"
)

func resultText(r *mcp.CallToolResult) string {
	if r == nil || len(r.Content) == 0 {
		return ""
	}
	return r.Content[0].(mcp.TextContent).Text
}

func (s *B2BCompanyToolsSuite) requireToolError(res *mcp.CallToolResult, err error, contains string) {
	s.Require().NoError(err)
	s.Require().True(res.IsError, "expected a tool error, got %s", resultText(res))
	s.Contains(resultText(res), contains)
}

// --- b2b/orders/list ---

func (s *B2BCompanyToolsSuite) TestOrderListDefaultsAndNextOffset() {
	s.mockBC.EXPECT().ListB2BOrders(gomock.Any(), bigcommerce.B2BOrderListParams{Limit: 50}).
		Return(&bigcommerce.B2BOrderPage{
			Orders:     []map[string]any{{"bcOrderId": 1}, {"bcOrderId": 2}},
			TotalCount: 5, Limit: 50,
		}, nil)

	res, err := s.callTool("b2b/orders/list", map[string]any{})
	s.Require().NoError(err)
	s.False(res.IsError, resultText(res))
	data := s.parseJSON(res)
	s.Equal(float64(2), data["count"])
	s.Equal(float64(5), data["total_count"])
	s.Equal(float64(2), data["next_offset"])
}

func (s *B2BCompanyToolsSuite) TestOrderListPassesFilters() {
	s.mockBC.EXPECT().ListB2BOrders(gomock.Any(), bigcommerce.B2BOrderListParams{
		CompanyID: 7, BCOrderID: 0, MinCreated: 1767225600, MaxModified: 1800000000,
		SortBy: "createdAt", OrderBy: "ASC", ShowExtra: true, ChannelIDs: []int{1, 3},
		Limit: 10, Offset: 20,
	}).Return(&bigcommerce.B2BOrderPage{Orders: []map[string]any{}, TotalCount: 20, Offset: 20, Limit: 10}, nil)

	res, err := s.callTool("b2b/orders/list", map[string]any{
		"company_id":      float64(7),
		"created_after":   "2026-01-01T00:00:00Z",
		"modified_before": float64(1800000000),
		"sort_by":         "createdAt",
		"order_by":        "ASC",
		"show_extra":      true,
		"channel_ids":     []any{float64(1), float64(3)},
		"limit":           float64(10),
		"offset":          float64(20),
	})
	s.Require().NoError(err)
	s.False(res.IsError, resultText(res))
	s.NotContains(s.parseJSON(res), "next_offset")
}

func (s *B2BCompanyToolsSuite) TestOrderListRejectsBadArgs() {
	cases := []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"limit": float64(251)}, "limit must be between 1 and 250"},
		{map[string]any{"offset": float64(-1)}, "offset"},
		{map[string]any{"sort_by": "total"}, "sort_by"},
		{map[string]any{"company_id": float64(0)}, "company_id must be positive"},
		{map[string]any{"created_after": "2026-02-01T00:00:00Z", "created_before": "2026-01-01T00:00:00Z"}, "created_after must be earlier"},
		{map[string]any{"modified_after": "yesterday"}, "modified_after must be RFC3339"},
		{map[string]any{"channel_ids": []any{"one"}}, "channel_ids[0]"},
	}
	for _, c := range cases {
		res, err := s.callTool("b2b/orders/list", c.args)
		s.requireToolError(res, err, c.want)
	}
}

// --- b2b/companies/bulk_update ---

func (s *B2BCompanyToolsSuite) TestCompanyBulkUpdatePreviewLooksUpEachCompany() {
	a, b := sampleCompany(), sampleCompany()
	b.CompanyID, b.CompanyName = 43, "Beta LLC"
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&a, nil)
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 43).Return(&b, nil)

	res, err := s.callTool("b2b/companies/bulk_update", map[string]any{
		"companies_json": `[{"company_id":42,"company_phone":" 555-0100 "},{"company_id":43,"customer_group_id":0}]`,
	})
	s.Require().NoError(err)
	s.False(res.IsError, resultText(res))
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
	changes := data["changes"].([]any)
	s.Len(changes, 2)
	first := changes[0].(map[string]any)
	s.Equal("Acme Corp", first["current_name"])
	s.Equal(map[string]any{"companyPhone": "555-0100"}, first["patch"])
	s.Equal(map[string]any{"customerGroupId": float64(0)}, changes[1].(map[string]any)["patch"])
}

func (s *B2BCompanyToolsSuite) TestCompanyBulkUpdatePreviewFailsOnUnknownCompany() {
	a := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&a, nil)
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 99).Return(nil, errors.New("404 not found"))

	res, err := s.callTool("b2b/companies/bulk_update", map[string]any{
		"companies_json": `[{"company_id":42,"company_city":"Austin"},{"company_id":99,"company_city":"Dallas"}]`,
	})
	s.requireToolError(res, err, "could not load companies: 99")
}

func (s *B2BCompanyToolsSuite) TestCompanyBulkUpdateConfirmedSendsItems() {
	s.mockBC.EXPECT().BulkUpdateB2BCompanies(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, items []bigcommerce.B2BCompanyBulkUpdateItem) (any, error) {
			s.Require().Len(items, 2)
			s.Equal(42, items[0].CompanyID)
			s.Equal("Acme Holdings", items[0].CompanyName)
			s.Equal([]bigcommerce.B2BExtraField{{FieldName: "Region", FieldValue: "West"}}, items[1].ExtraFields)
			return []any{}, nil
		})

	res, err := s.callTool("b2b/companies/bulk_update", map[string]any{
		"companies_json": `[{"company_id":42,"company_name":"Acme Holdings"},{"company_id":43,"extra_fields":[{"fieldName":"Region","fieldValue":"West"}]}]`,
		"confirmed":      true,
	})
	s.Require().NoError(err)
	s.False(res.IsError, resultText(res))
	data := s.parseJSON(res)
	s.Equal("updated", data["status"])
	s.Equal([]any{float64(42), float64(43)}, data["company_ids"])
}

func (s *B2BCompanyToolsSuite) TestCompanyBulkUpdateValidation() {
	eleven := "[" + strings.TrimSuffix(strings.Repeat(`{"company_id":1,"company_city":"X"},`, 11), ",") + "]"
	cases := []struct {
		raw  string
		want string
	}{
		{`[{"company_id":42,"companyName":"Acme"}]`, `unknown field "companyName"`},
		{`[{"company_id":42,"company_city":"A"},{"company_id":42,"company_city":"B"}]`, "company 42 appears more than once"},
		{`[{"company_id":42,"company_name":"  "}]`, "company_name must not be empty"},
		{`[{"company_id":42}]`, "company 42 has no fields to update"},
		{`[{"company_id":42,"company_email":"not-an-email"}]`, "is not an email address"},
		{`[{"company_id":42,"company_state":"` + strings.Repeat("x", 51) + `"}]`, "company_state is longer than 50"},
		{`[{"company_id":0,"company_city":"A"}]`, "company_id must be a positive integer"},
		{`[]`, "at least one row"},
		{eleven, "at most 10 rows"},
		{`{"company_id":42}`, "invalid companies_json"},
	}
	for _, c := range cases {
		res, err := s.callTool("b2b/companies/bulk_update", map[string]any{"companies_json": c.raw})
		s.requireToolError(res, err, c.want)
	}
}

// --- b2b/companies/addresses/bulk_create ---

func (s *B2BCompanyToolsSuite) TestAddressBulkCreatePreview() {
	a := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&a, nil)

	res, err := s.callTool("b2b/companies/addresses/bulk_create", map[string]any{
		"addresses_json": `[
			{"company_id":42,"address_line1":"1 Main St","city":"Austin","country":"United States","is_billing":true,"is_default_billing":true},
			{"company_id":42,"address_line1":"2 Side St","city":"Toronto","country":"Canada","country_code":"ca","is_billing":true,"is_default_billing":true}
		]`,
	})
	s.Require().NoError(err)
	s.False(res.IsError, resultText(res))
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
	payload := data["payload"].([]any)
	s.Equal("US", payload[0].(map[string]any)["countryCode"])
	s.Equal("CA", payload[1].(map[string]any)["countryCode"])
	s.Contains(data["warnings"].([]any)[0], "company 42 has 2 rows marked default billing")
	s.Equal(float64(2), data["companies"].([]any)[0].(map[string]any)["new_rows"])
}

func (s *B2BCompanyToolsSuite) TestAddressBulkCreateConfirmed() {
	s.mockBC.EXPECT().BulkCreateB2BAddresses(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, items []bigcommerce.B2BAddressCreate) (any, error) {
			s.Require().Len(items, 1)
			s.Equal(bigcommerce.B2BAddressCreate{
				CompanyID: 42, AddressLine1: "1 Main St", City: "Austin", Country: "USA",
				CountryCode: "US", StateCode: "TX", IsShipping: true,
			}, items[0])
			return map[string]any{}, nil
		})

	res, err := s.callTool("b2b/companies/addresses/bulk_create", map[string]any{
		"addresses_json": `[{"company_id":42,"address_line1":"1 Main St","city":"Austin","country":"USA","state_code":"TX","is_shipping":true}]`,
		"confirmed":      true,
	})
	s.Require().NoError(err)
	s.False(res.IsError, resultText(res))
	s.Equal("created", s.parseJSON(res)["status"])
}

func (s *B2BCompanyToolsSuite) TestAddressBulkCreateValidation() {
	cases := []struct {
		raw  string
		want string
	}{
		{`[{"company_id":42,"address_line1":"1 Main","city":"Toronto","country":"Canada"}]`, `country_code (ISO2) is required for "Canada"`},
		{`[{"company_id":42,"address_line1":"1 Main","city":"Toronto","country":"Canada","country_code":"CAN"}]`, "two-letter ISO code"},
		{`[{"company_id":42,"city":"Austin","country":"US"}]`, "address_line1, city and country are required"},
		{`[{"company_id":42,"address_line1":"1 Main","city":"Austin","country":"US","zip":"78701"}]`, `unknown field "zip"`},
	}
	for _, c := range cases {
		res, err := s.callTool("b2b/companies/addresses/bulk_create", map[string]any{"addresses_json": c.raw})
		s.requireToolError(res, err, c.want)
	}
}

// --- b2b/quotes/send_email ---

func sampleQuoteForEmail() map[string]any {
	return map[string]any{
		"quoteNumber": "Q-1007",
		"quoteTitle":  "Spring restock",
		"contactInfo": map[string]any{"email": "Buyer@Example.com", "name": "Pat Buyer"},
	}
}

func (s *B2BCompanyToolsSuite) TestQuoteSendEmailPreview() {
	s.mockBC.EXPECT().GetB2BQuote(gomock.Any(), 7).Return(sampleQuoteForEmail(), nil)

	res, err := s.callTool("b2b/quotes/send_email", map[string]any{
		"quote_id": float64(7),
		"template": "Simple",
		"cc":       []any{"rep@example.com", "REP@example.com"},
	})
	s.Require().NoError(err)
	s.False(res.IsError, resultText(res))
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
	s.Equal("Buyer@Example.com", data["to"])
	s.Equal([]any{"rep@example.com"}, data["cc"])
	s.Equal("Q-1007", data["quote_number"])
}

func (s *B2BCompanyToolsSuite) TestQuoteSendEmailConfirmed() {
	s.mockBC.EXPECT().GetB2BQuote(gomock.Any(), 7).Return(sampleQuoteForEmail(), nil)
	s.mockBC.EXPECT().SendB2BQuoteEmail(gomock.Any(), bigcommerce.B2BQuoteEmail{
		QuoteID: "7", Email: "Buyer@Example.com", WithAttach: true,
		EmailTemplate: "Modern with checkout link", EmailLang: "fr",
	}).Return(nil)

	res, err := s.callTool("b2b/quotes/send_email", map[string]any{
		"quote_id":   float64(7),
		"template":   "Modern with checkout link",
		"email":      "buyer@example.com",
		"attach_pdf": true,
		"language":   "fr",
		"confirmed":  true,
	})
	s.Require().NoError(err)
	s.False(res.IsError, resultText(res))
	s.Equal("sent", s.parseJSON(res)["status"])
}

func (s *B2BCompanyToolsSuite) TestQuoteSendEmailRejectsBeforeLookup() {
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"quote_id": float64(7), "template": "Fancy"}, "template must be one of"},
		{map[string]any{"quote_id": float64(7), "template": "Simple", "language": "pt"}, "language must be one of"},
		{map[string]any{"quote_id": float64(7), "template": "Simple", "cc": []any{"a@x.com, b@x.com"}}, "cc[0] must be a single email address"},
	} {
		res, err := s.callTool("b2b/quotes/send_email", c.args)
		s.requireToolError(res, err, c.want)
	}
}

func (s *B2BCompanyToolsSuite) TestQuoteSendEmailRecipientChecks() {
	s.mockBC.EXPECT().GetB2BQuote(gomock.Any(), 7).Return(sampleQuoteForEmail(), nil).Times(2)
	res, err := s.callTool("b2b/quotes/send_email", map[string]any{"quote_id": float64(7), "template": "Simple", "email": "other@example.com"})
	s.requireToolError(res, err, "does not match the buyer email")
	res, err = s.callTool("b2b/quotes/send_email", map[string]any{"quote_id": float64(7), "template": "Simple", "cc": []any{"buyer@example.com"}})
	s.requireToolError(res, err, "cc includes the buyer")

	s.mockBC.EXPECT().GetB2BQuote(gomock.Any(), 8).Return(map[string]any{"quoteNumber": "Q-8"}, nil)
	res, err = s.callTool("b2b/quotes/send_email", map[string]any{"quote_id": float64(8), "template": "Simple"})
	s.requireToolError(res, err, "has no buyer email")
}
