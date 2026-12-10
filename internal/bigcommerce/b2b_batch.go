package bigcommerce

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// MaxB2BBatchSize is the B2B Edition limit for the bulk company and bulk
// address endpoints: larger bodies are rejected with 413.
const MaxB2BBatchSize = 10

// B2BCompanyBulkUpdateItem is one entry of PUT /companies/bulk: the company
// ID plus the same profile fields as a single-company update.
type B2BCompanyBulkUpdateItem struct {
	CompanyID int `json:"companyId"`
	B2BCompanyUpdate
}

// BulkUpdateB2BCompanies updates up to 10 companies in one request
// (PUT /companies/bulk). The response data is passed through as-is because
// its shape is not documented beyond an envelope.
func (c *B2BClient) BulkUpdateB2BCompanies(ctx context.Context, items []B2BCompanyBulkUpdateItem) (any, error) {
	if err := checkB2BBatchSize(len(items), "companies"); err != nil {
		return nil, err
	}
	body, err := c.B2BPut(ctx, "companies/bulk", items)
	if err != nil {
		return nil, fmt.Errorf("bulk update B2B companies: %w", err)
	}
	return b2bEnvelopeData(body), nil
}

// BulkCreateB2BAddresses creates up to 10 company addresses in one request
// (POST /addresses/bulk). Addresses may belong to different companies.
func (c *B2BClient) BulkCreateB2BAddresses(ctx context.Context, items []B2BAddressCreate) (any, error) {
	if err := checkB2BBatchSize(len(items), "addresses"); err != nil {
		return nil, err
	}
	body, err := c.B2BPost(ctx, "addresses/bulk", items)
	if err != nil {
		return nil, fmt.Errorf("bulk create B2B addresses: %w", err)
	}
	return b2bEnvelopeData(body), nil
}

// B2BOrderListParams filters GET /orders on the B2B Management API. Zero
// values are omitted. Times are Unix seconds.
type B2BOrderListParams struct {
	CompanyID   int
	BCOrderID   int
	MinCreated  int64
	MaxCreated  int64
	MinModified int64
	MaxModified int64
	SortBy      string // createdAt | updatedAt
	OrderBy     string // ASC | DESC
	ShowExtra   bool
	ChannelIDs  []int
	Limit       int
	Offset      int
}

// B2BOrderPage is one page of B2B orders plus the total match count.
type B2BOrderPage struct {
	Orders     []map[string]any `json:"orders"`
	TotalCount int              `json:"total_count"`
	Offset     int              `json:"offset"`
	Limit      int              `json:"limit"`
}

// ListB2BOrders returns a single page of B2B Edition orders. Unlike the
// other B2B list calls it does not walk every page: the endpoint also returns
// B2C and guest orders, so a store-wide walk can be very large.
func (c *B2BClient) ListB2BOrders(ctx context.Context, p B2BOrderListParams) (*B2BOrderPage, error) {
	q := url.Values{}
	setPositive := func(key string, v int64) {
		if v > 0 {
			q.Set(key, strconv.FormatInt(v, 10))
		}
	}
	setPositive("companyId", int64(p.CompanyID))
	setPositive("bcOrderId", int64(p.BCOrderID))
	setPositive("minCreated", p.MinCreated)
	setPositive("maxCreated", p.MaxCreated)
	setPositive("minModified", p.MinModified)
	setPositive("maxModified", p.MaxModified)
	if p.SortBy != "" {
		q.Set("sortBy", p.SortBy)
	}
	if p.OrderBy != "" {
		q.Set("orderBy", p.OrderBy)
	}
	if p.ShowExtra {
		q.Set("showExtra", "true")
	}
	for _, id := range p.ChannelIDs {
		q.Add("channelIds[]", strconv.Itoa(id))
	}
	q.Set("limit", strconv.Itoa(p.Limit))
	q.Set("offset", strconv.Itoa(p.Offset))

	body, err := c.B2BGet(ctx, "orders?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("list B2B orders: %w", err)
	}
	var resp B2BListResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("list B2B orders: parse response: %w", err)
	}
	orders := []map[string]any{}
	if len(resp.Data) > 0 && string(resp.Data) != "null" {
		if err := json.Unmarshal(resp.Data, &orders); err != nil {
			return nil, fmt.Errorf("list B2B orders: parse items: %w", err)
		}
	}
	return &B2BOrderPage{
		Orders:     orders,
		TotalCount: resp.Meta.Pagination.TotalCount,
		Offset:     p.Offset,
		Limit:      p.Limit,
	}, nil
}

// B2BQuoteEmail is the request body for POST /rfq/emails.
type B2BQuoteEmail struct {
	QuoteID       string   `json:"quoteId"`
	Email         string   `json:"email"`
	WithAttach    bool     `json:"withAttach"`
	EmailTemplate string   `json:"emailTemplate"`
	CCTo          []string `json:"ccTo,omitempty"`
	EmailLang     string   `json:"emailLang,omitempty"`
}

// B2BQuoteEmailTemplates are the template names POST /rfq/emails accepts.
// The name must match exactly.
var B2BQuoteEmailTemplates = []string{
	"Simple",
	"Simple with Pictures",
	"Waves with Pictures",
	"Sky",
	"Dots",
	"Database with checkout button",
	"Modern with checkout link",
	"Modern without checkout link",
}

// B2BQuoteEmailLanguages are the emailLang codes POST /rfq/emails accepts.
var B2BQuoteEmailLanguages = []string{"en", "nl", "de", "fr", "it", "ja", "zh", "es"}

// SendB2BQuoteEmail emails a quote to its buyer (POST /rfq/emails). The
// recipient must be the buyer email on the quote; ccTo adds recipients.
func (c *B2BClient) SendB2BQuoteEmail(ctx context.Context, req B2BQuoteEmail) error {
	if _, err := c.B2BPost(ctx, "rfq/emails", req); err != nil {
		return fmt.Errorf("send B2B quote %s email: %w", req.QuoteID, err)
	}
	return nil
}

func checkB2BBatchSize(n int, label string) error {
	if n == 0 {
		return fmt.Errorf("no %s to send", label)
	}
	if n > MaxB2BBatchSize {
		return fmt.Errorf("at most %d %s per request, got %d", MaxB2BBatchSize, label, n)
	}
	return nil
}

// b2bEnvelopeData returns the decoded `data` member of a B2B response, or
// nil when the body is empty or not an envelope.
func b2bEnvelopeData(body []byte) any {
	var resp B2BSingleResponse
	if err := json.Unmarshal(body, &resp); err != nil || len(resp.Data) == 0 {
		return nil
	}
	var out any
	if err := json.Unmarshal(resp.Data, &out); err != nil {
		return nil
	}
	return out
}
