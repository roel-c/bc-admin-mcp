package b2b_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/session"
	"github.com/roel-c/bc-admin-mcp/internal/tools/b2b"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
)

type B2BCompanyToolsSuite struct {
	suite.Suite
	ctrl         *gomock.Controller
	mockBC       *MockB2BCompanyAPI
	mockDeleter  *MockBCCustomerManager
	mockCheckout *MockQuoteCheckoutAPI
	ct           *b2b.CompanyTools
	reg          *discovery.Registry
	uploadDir    string
}

func TestB2BCompanyToolsSuite(t *testing.T) {
	suite.Run(t, new(B2BCompanyToolsSuite))
}

func (s *B2BCompanyToolsSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.mockBC = NewMockB2BCompanyAPI(s.ctrl)
	s.mockDeleter = NewMockBCCustomerManager(s.ctrl)
	s.mockCheckout = NewMockQuoteCheckoutAPI(s.ctrl)
	s.uploadDir = s.T().TempDir()
	s.ct = b2b.NewCompanyTools(s.mockBC, s.mockDeleter, session.NewStore(60*time.Second), s.uploadDir)
	s.ct.SetCheckoutAPI(s.mockCheckout)
	// Order-index retries must not sleep in unit tests.
	s.ct.SetSleepForTest(func(context.Context, time.Duration) error { return nil })
	s.reg = discovery.NewRegistry()
	s.reg.RegisterCategory("b2b", "B2B Edition")
	s.reg.RegisterCategory("b2b/companies", "Company management")
	s.reg.RegisterCategory("b2b/companies/users", "Company users")
	s.reg.RegisterCategory("b2b/companies/addresses", "Company addresses")
	s.reg.RegisterCategory("b2b/companies/attachments", "Company attachments")
	s.reg.RegisterCategory("b2b/companies/roles", "Company roles")
	s.reg.RegisterCategory("b2b/companies/permissions", "Company permissions")
	s.reg.RegisterCategory("b2b/companies/hierarchy", "Account hierarchy")
	s.reg.RegisterCategory("b2b/channels", "B2B channels")
	s.reg.RegisterCategory("b2b/orders", "B2B orders")
	s.reg.RegisterCategory("b2b/invoices", "B2B invoices")
	s.reg.RegisterCategory("b2b/receipts", "B2B receipts")
	s.reg.RegisterCategory("b2b/receipts/lines", "Receipt lines")
	s.reg.RegisterCategory("b2b/quotes", "B2B quotes")
	s.reg.RegisterCategory("b2b/quotes/shipping", "Quote shipping")
	s.reg.RegisterCategory("b2b/payments", "B2B payments")
	s.reg.RegisterCategory("b2b/companies/payments", "Company payments")
	s.reg.RegisterCategory("b2b/companies/credit", "Company credit")
	s.reg.RegisterCategory("b2b/companies/payment_terms", "Company payment terms")
	s.reg.RegisterCategory("b2b/sales_staff", "Sales staff")
	s.reg.RegisterCategory("b2b/super_admins", "Super admins")
	s.reg.RegisterCategory("b2b/companies/super_admins", "Company super admins")
	s.reg.RegisterCategory("b2b/shopping_lists", "Shopping lists")
	s.reg.RegisterCategory("b2b/payment_records", "Payment records")
	s.ct.RegisterTools(s.reg)
}

func (s *B2BCompanyToolsSuite) TearDownTest() { s.ctrl.Finish() }

func (s *B2BCompanyToolsSuite) callTool(toolPath string, args map[string]any) (*mcp.CallToolResult, error) {
	def := s.reg.GetTool(toolPath)
	s.Require().NotNil(def, "tool %q not found", toolPath)
	return def.Handler(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: toolPath, Arguments: args},
	})
}

func (s *B2BCompanyToolsSuite) parseJSON(r *mcp.CallToolResult) map[string]any {
	s.Require().NotNil(r)
	s.Require().NotEmpty(r.Content)
	var out map[string]any
	s.Require().NoError(json.Unmarshal([]byte(r.Content[0].(mcp.TextContent).Text), &out))
	return out
}

// expectSingleChannelStore makes ListB2BChannels report one storefront
// (channelId 1001), so the multi-storefront channel guard does not trigger.
func (s *B2BCompanyToolsSuite) expectSingleChannelStore() {
	s.mockBC.EXPECT().ListB2BChannels(gomock.Any()).Return([]bigcommerce.B2BChannel{
		{ID: 1, ChannelID: 1001, Name: "Main", Type: "storefront", Status: "active"},
	}, nil).AnyTimes()
}

// expectMultiChannelStore makes ListB2BChannels report two storefronts, using
// distinct B2B internal ids (2933/2931) and channelIds (1741970/1763063) as on
// the live demo store.
func (s *B2BCompanyToolsSuite) expectMultiChannelStore() {
	s.mockBC.EXPECT().ListB2BChannels(gomock.Any()).Return([]bigcommerce.B2BChannel{
		{ID: 2933, ChannelID: 1741970, Type: "storefront", Platform: "bigcommerce", Status: "active"},
		{ID: 2931, ChannelID: 1763063, Type: "storefront", Platform: "bigcommerce", Status: "active"},
	}, nil).AnyTimes()
}

func sampleCompany() bigcommerce.B2BCompany {
	return bigcommerce.B2BCompany{
		CompanyID: 42, CompanyName: "Acme Corp", CompanyEmail: "acme@example.com",
		CompanyStatus: 1, City: "New York", Country: "US",
	}
}

// --- b2b/companies/list ---

func (s *B2BCompanyToolsSuite) TestCompanyListReturnsCompanies() {
	s.mockBC.EXPECT().ListB2BCompanies(gomock.Any(), "").Return([]bigcommerce.B2BCompany{sampleCompany()}, nil)

	res, err := s.callTool("b2b/companies/list", map[string]any{})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal(float64(1), data["total"])
}

func (s *B2BCompanyToolsSuite) TestCompanyListWithStatusFilter() {
	s.mockBC.EXPECT().ListB2BCompanies(gomock.Any(), "companyStatus=1").Return([]bigcommerce.B2BCompany{sampleCompany()}, nil)

	res, err := s.callTool("b2b/companies/list", map[string]any{"status": float64(1)})
	s.NoError(err)
	s.False(res.IsError)
}

// --- b2b/companies/get ---

func (s *B2BCompanyToolsSuite) TestCompanyGetReturnsCompany() {
	s.mockBC.EXPECT().ListB2BUsers(gomock.Any(), "companyId=42").Return(nil, nil)
	co := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&co, nil)

	res, err := s.callTool("b2b/companies/get", map[string]any{"company_id": float64(42)})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	company := data["company"].(map[string]any)
	s.Equal("Acme Corp", company["company_name"])
	s.Equal("approved", company["status_label"])
}

// --- b2b/companies/create ---

func (s *B2BCompanyToolsSuite) TestCompanyCreatePreview() {
	s.expectSingleChannelStore()
	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name":     "Acme Corp",
		"company_email":    "info@acme.com",
		"company_phone":    "5555550100",
		"company_country":  "US",
		"admin_email":      "admin@acme.com",
		"admin_first_name": "Admin",
		"admin_last_name":  "User",
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateRejectsNoCompanyEmail() {
	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name":     "Acme Corp",
		"company_phone":    "5555550100",
		"company_country":  "US",
		"admin_email":      "admin@acme.com",
		"admin_first_name": "Admin",
		"admin_last_name":  "User",
	})
	s.NoError(err)
	s.True(res.IsError)
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateRejectsNoCountry() {
	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name":     "Acme Corp",
		"company_email":    "info@acme.com",
		"company_phone":    "5555550100",
		"admin_email":      "admin@acme.com",
		"admin_first_name": "Admin",
		"admin_last_name":  "User",
	})
	s.NoError(err)
	s.True(res.IsError)
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateConfirmed() {
	s.expectSingleChannelStore()
	co := sampleCompany()
	s.mockBC.EXPECT().CreateB2BCompany(gomock.Any(), gomock.Any()).Return(&co, nil)
	// Create now re-fetches the full record (sparse create response).
	full := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&full, nil)

	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name":     "Acme Corp",
		"company_email":    "info@acme.com",
		"company_phone":    "5555550100",
		"company_country":  "US",
		"admin_email":      "admin@acme.com",
		"admin_first_name": "Admin",
		"admin_last_name":  "User",
		"confirmed":        true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("created", data["status"])
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateWithCustomerGroupIDPreview() {
	s.expectSingleChannelStore()
	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name":      "Acme Corp",
		"company_email":     "info@acme.com",
		"company_phone":     "5555550100",
		"company_country":   "US",
		"admin_email":       "admin@acme.com",
		"admin_first_name":  "Admin",
		"admin_last_name":   "User",
		"customer_group_id": float64(19),
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
	payload := data["payload"].(map[string]any)
	s.Equal(float64(19), payload["customerGroupId"])
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateWithChannelIDsPreview() {
	s.expectSingleChannelStore()
	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name":      "Acme Corp",
		"company_email":     "info@acme.com",
		"company_phone":     "5555550100",
		"company_country":   "US",
		"admin_email":       "admin@acme.com",
		"admin_first_name":  "Admin",
		"admin_last_name":   "User",
		"origin_channel_id": float64(1001),
		"channel_ids":       []any{float64(1001)},
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
	payload := data["payload"].(map[string]any)
	s.Equal(float64(1001), payload["originChannelId"])
	chs := payload["channelIds"].([]any)
	s.Require().Len(chs, 1)
	s.Equal(float64(1001), chs[0])
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateRejectsInvalidChannelIDs() {
	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name":     "Acme Corp",
		"company_email":    "info@acme.com",
		"company_phone":    "5555550100",
		"company_country":  "US",
		"admin_email":      "admin@acme.com",
		"admin_first_name": "Admin",
		"admin_last_name":  "User",
		"channel_ids":      []any{float64(0)},
	})
	s.NoError(err)
	s.True(res.IsError)
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateRejectsNegativeCustomerGroupID() {
	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name":      "Acme Corp",
		"company_email":     "info@acme.com",
		"company_phone":     "5555550100",
		"company_country":   "US",
		"admin_email":       "admin@acme.com",
		"admin_first_name":  "Admin",
		"admin_last_name":   "User",
		"customer_group_id": float64(-1),
	})
	s.NoError(err)
	s.True(res.IsError)
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateRejectsNoAdminEmail() {
	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name":  "Acme Corp",
		"company_phone": "5555550100",
	})
	s.NoError(err)
	s.True(res.IsError)
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateRejectsNoPhone() {
	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name": "Acme Corp",
		"admin_email":  "admin@acme.com",
	})
	s.NoError(err)
	s.True(res.IsError)
}

// --- b2b/companies/update ---

func (s *B2BCompanyToolsSuite) TestCompanyUpdatePreviewFetchesCompany() {
	co := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&co, nil)

	res, err := s.callTool("b2b/companies/update", map[string]any{
		"company_id":   float64(42),
		"company_name": "Acme Corp 2",
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
}

func (s *B2BCompanyToolsSuite) TestCompanyUpdateConfirmed() {
	co := sampleCompany()
	updated := sampleCompany()
	updated.CompanyName = "Acme Corp 2"
	full := sampleCompany()
	full.CompanyName = "Acme Corp 2"
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&co, nil)
	s.mockBC.EXPECT().UpdateB2BCompany(gomock.Any(), 42, gomock.Any()).Return(&updated, nil)
	// Update response is sparse; the handler re-fetches for a useful confirmation.
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&full, nil)

	res, err := s.callTool("b2b/companies/update", map[string]any{
		"company_id":   float64(42),
		"company_name": "Acme Corp 2",
		"confirmed":    true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("updated", data["status"])
	company := data["company"].(map[string]any)
	s.Equal("Acme Corp 2", company["company_name"])
}

func (s *B2BCompanyToolsSuite) TestCompanyUpdateCustomerGroupIDConfirmed() {
	co := sampleCompany()
	sparse := bigcommerce.B2BCompany{} // BC's real update response is near-empty
	full := sampleCompany()
	full.BCGroupID = 19
	full.BCGroupName = "Wholesale Buyers"
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&co, nil)
	s.mockBC.EXPECT().UpdateB2BCompany(gomock.Any(), 42, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ int, patch bigcommerce.B2BCompanyUpdate) (*bigcommerce.B2BCompany, error) {
			s.Require().NotNil(patch.CustomerGroupID)
			s.Equal(19, *patch.CustomerGroupID)
			return &sparse, nil
		})
	// Handler re-fetches to work around the sparse update response.
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&full, nil)

	res, err := s.callTool("b2b/companies/update", map[string]any{
		"company_id":        float64(42),
		"customer_group_id": float64(19),
		"confirmed":         true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("updated", data["status"])
	company := data["company"].(map[string]any)
	s.Equal(float64(19), company["bc_group_id"])
}

func (s *B2BCompanyToolsSuite) TestCompanyUpdateAllowsUnassigningCustomerGroupWithZero() {
	co := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&co, nil)

	res, err := s.callTool("b2b/companies/update", map[string]any{
		"company_id":        float64(42),
		"customer_group_id": float64(0),
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
	patch := data["patch"].(map[string]any)
	s.Equal(float64(0), patch["customerGroupId"])
}

// --- b2b/companies/set_status ---

func (s *B2BCompanyToolsSuite) TestCompanySetStatusPreview() {
	res, err := s.callTool("b2b/companies/set_status", map[string]any{
		"company_id": float64(42),
		"action":     "approved",
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
}

func (s *B2BCompanyToolsSuite) TestCompanySetStatusRejectsInvalidAction() {
	res, err := s.callTool("b2b/companies/set_status", map[string]any{
		"company_id": float64(42),
		"action":     "banned",
	})
	s.NoError(err)
	s.True(res.IsError)
}

func (s *B2BCompanyToolsSuite) TestCompanySetStatusConfirmed() {
	co := sampleCompany()
	s.mockBC.EXPECT().SetB2BCompanyStatus(gomock.Any(), 42, "approved").Return(&co, nil)

	res, err := s.callTool("b2b/companies/set_status", map[string]any{
		"company_id": float64(42),
		"action":     "approved",
		"confirmed":  true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("updated", data["status"])
}

// --- b2b/companies/delete ---

func (s *B2BCompanyToolsSuite) TestCompanyDeletePreviewListsLinkedCustomers() {
	co := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&co, nil)
	// Default delete_bc_customers=true, so the preview lists company users to
	// surface the linked BC customer accounts that will also be removed. The
	// admin's bcCustomerId is 0 (typical of company-create), so it is resolved
	// by email; the buyer carries an explicit bcCustomerId.
	s.mockBC.EXPECT().ListB2BUsers(gomock.Any(), "companyId=42").Return([]bigcommerce.B2BUser{
		{ID: 1, CompanyID: 42, Email: "admin@acme.com", FirstName: "Ada", LastName: "Admin", Role: 0, BCCustomerID: 0},
		{ID: 2, CompanyID: 42, Email: "buyer@acme.com", FirstName: "Bo", LastName: "Buyer", Role: 1, BCCustomerID: 52},
	}, nil)
	s.mockDeleter.EXPECT().SearchCustomers(gomock.Any(), gomock.Any()).Return([]bigcommerce.Customer{
		{ID: 51, Email: "admin@acme.com"},
	}, nil)

	res, err := s.callTool("b2b/companies/delete", map[string]any{"company_id": float64(42)})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
	s.Equal(true, data["delete_bc_customers"])
	linked := data["linked_bc_customers"].([]any)
	s.Len(linked, 2)
}

func (s *B2BCompanyToolsSuite) TestCompanyDeleteConfirmedCascadesToCustomers() {
	co := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&co, nil)
	s.mockBC.EXPECT().ListB2BUsers(gomock.Any(), "companyId=42").Return([]bigcommerce.B2BUser{
		{ID: 1, CompanyID: 42, Email: "admin@acme.com", Role: 0, BCCustomerID: 0},
		{ID: 2, CompanyID: 42, Email: "buyer@acme.com", Role: 1, BCCustomerID: 52},
		{ID: 3, CompanyID: 42, Email: "portal-only@acme.com", Role: 2, BCCustomerID: 0},
	}, nil)
	// Emails with bcCustomerId=0 are resolved against the core store. The admin
	// maps to customer 51; the portal-only user has no BC account.
	s.mockDeleter.EXPECT().SearchCustomers(gomock.Any(), gomock.Any()).Return([]bigcommerce.Customer{
		{ID: 51, Email: "admin@acme.com"},
	}, nil)
	s.mockBC.EXPECT().DeleteB2BCompany(gomock.Any(), 42).Return(nil)
	// Only users with a resolved BC customer (51 via email, 52 explicit) are
	// deleted; the portal-only user (no BC account) is skipped.
	s.mockDeleter.EXPECT().DeleteCustomers(gomock.Any(), []int{51, 52}).Return(nil)

	res, err := s.callTool("b2b/companies/delete", map[string]any{
		"company_id": float64(42),
		"confirmed":  true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("deleted", data["status"])
	s.Equal(true, data["bc_customers_deleted"])
}

func (s *B2BCompanyToolsSuite) TestCompanyDeleteKeepsCustomersWhenOptedOut() {
	co := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&co, nil)
	s.mockBC.EXPECT().DeleteB2BCompany(gomock.Any(), 42).Return(nil)
	// delete_bc_customers=false: no user lookup, no customer deletion.

	res, err := s.callTool("b2b/companies/delete", map[string]any{
		"company_id":          float64(42),
		"delete_bc_customers": false,
		"confirmed":           true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("deleted", data["status"])
	s.Nil(data["bc_customers_deleted"])
}

func (s *B2BCompanyToolsSuite) TestCompanyDeletePartialSuccessOnCustomerFailure() {
	co := sampleCompany()
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 42).Return(&co, nil)
	s.mockBC.EXPECT().ListB2BUsers(gomock.Any(), "companyId=42").Return([]bigcommerce.B2BUser{
		{ID: 1, CompanyID: 42, Email: "admin@acme.com", Role: 0, BCCustomerID: 51},
	}, nil)
	s.mockBC.EXPECT().DeleteB2BCompany(gomock.Any(), 42).Return(nil)
	s.mockDeleter.EXPECT().DeleteCustomers(gomock.Any(), []int{51}).Return(errors.New("boom"))

	res, err := s.callTool("b2b/companies/delete", map[string]any{
		"company_id": float64(42),
		"confirmed":  true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("partial_success", data["status"])
	s.Equal(false, data["bc_customers_deleted"])
}

// --- b2b/companies/bulk_create ---

func (s *B2BCompanyToolsSuite) TestCompanyBulkCreatePreviewThenConfirm() {
	s.expectSingleChannelStore()
	prev, err := s.callTool("b2b/companies/bulk_create", map[string]any{
		"companies_json": `[{"company_name":"Acme HQ","company_email":"hq@acme.com","company_phone":"555","company_country":"US","admin_first_name":"A","admin_last_name":"Admin","admin_email":"a@acme.com"},{"company_name":"Acme West","company_email":"west@acme.com","company_phone":"556","company_country":"US","admin_first_name":"B","admin_last_name":"Admin","admin_email":"b@acme.com"}]`,
	})
	s.NoError(err)
	data := s.parseJSON(prev)
	s.Equal("preview", data["status"])
	s.Equal(float64(2), data["count"])

	s.mockBC.EXPECT().BulkCreateB2BCompanies(gomock.Any(), gomock.Any()).Return([]int{101, 102}, nil)
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 101).Return(&bigcommerce.B2BCompany{CompanyID: 101, CompanyName: "Acme HQ"}, nil)
	s.mockBC.EXPECT().GetB2BCompany(gomock.Any(), 102).Return(&bigcommerce.B2BCompany{CompanyID: 102, CompanyName: "Acme West"}, nil)

	res, err := s.callTool("b2b/companies/bulk_create", map[string]any{
		"companies_json": `[{"company_name":"Acme HQ","company_email":"hq@acme.com","company_phone":"555","company_country":"US","admin_first_name":"A","admin_last_name":"Admin","admin_email":"a@acme.com"},{"company_name":"Acme West","company_email":"west@acme.com","company_phone":"556","company_country":"US","admin_first_name":"B","admin_last_name":"Admin","admin_email":"b@acme.com"}]`,
		"confirmed":      true,
	})
	s.NoError(err)
	out := s.parseJSON(res)
	s.Equal("created", out["status"])
	s.Equal(float64(2), out["count"])
}

// --- b2b/companies/users/list ---

func (s *B2BCompanyToolsSuite) TestUserListReturnsUsers() {
	s.mockBC.EXPECT().ListB2BUsers(gomock.Any(), "companyId=42").Return([]bigcommerce.B2BUser{
		{ID: 1, CompanyID: 42, Email: "buyer@acme.com", FirstName: "Jane", LastName: "Doe", Role: 1},
	}, nil)
	s.mockDeleter.EXPECT().SearchCustomers(gomock.Any(), map[string]string{
		"email:in": "buyer@acme.com",
	}).Return([]bigcommerce.Customer{{ID: 99, Email: "buyer@acme.com"}}, nil)

	res, err := s.callTool("b2b/companies/users/list", map[string]any{"company_id": float64(42)})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal(float64(1), data["total"])
	users := data["users"].([]any)
	user := users[0].(map[string]any)
	s.Equal(float64(99), user["bc_customer_id"])
}

func (s *B2BCompanyToolsSuite) TestUserListSkipsEnrichmentWhenBCCustomerIDPresent() {
	s.mockBC.EXPECT().ListB2BUsers(gomock.Any(), "companyId=42").Return([]bigcommerce.B2BUser{
		{ID: 1, CompanyID: 42, Email: "buyer@acme.com", Role: 1, BCCustomerID: 55},
	}, nil)

	res, err := s.callTool("b2b/companies/users/list", map[string]any{"company_id": float64(42)})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	user := data["users"].([]any)[0].(map[string]any)
	s.Equal(float64(55), user["bc_customer_id"])
}

// --- b2b/companies/users/create ---

func (s *B2BCompanyToolsSuite) TestUserCreatePreview() {
	s.expectSingleChannelStore()
	res, err := s.callTool("b2b/companies/users/create", map[string]any{
		"company_id": float64(42),
		"email":      "buyer@acme.com",
		"first_name": "Jane",
		"last_name":  "Doe",
		"role":       float64(1),
	})
	s.NoError(err)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
}

func (s *B2BCompanyToolsSuite) TestUserCreateWithChannelIDsPreview() {
	s.expectSingleChannelStore()
	res, err := s.callTool("b2b/companies/users/create", map[string]any{
		"company_id":        float64(42),
		"email":             "buyer@acme.com",
		"first_name":        "Jane",
		"last_name":         "Doe",
		"role":              float64(1),
		"origin_channel_id": float64(1001),
		"channel_ids":       []any{float64(1001)},
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
	payload := data["payload"].(map[string]any)
	s.Equal(float64(1001), payload["originChannelId"])
	chs := payload["channelIds"].([]any)
	s.Require().Len(chs, 1)
	s.Equal(float64(1001), chs[0])
}

func (s *B2BCompanyToolsSuite) TestUserCreateConfirmed() {
	s.expectSingleChannelStore()
	u := bigcommerce.B2BUser{ID: 10, CompanyID: 42, Email: "buyer@acme.com", Role: 1}
	s.mockBC.EXPECT().CreateB2BUser(gomock.Any(), gomock.Any()).Return(&u, nil)
	s.mockDeleter.EXPECT().SearchCustomers(gomock.Any(), map[string]string{
		"email:in": "buyer@acme.com",
	}).Return([]bigcommerce.Customer{{ID: 77, Email: "buyer@acme.com"}}, nil)

	res, err := s.callTool("b2b/companies/users/create", map[string]any{
		"company_id": float64(42),
		"email":      "buyer@acme.com",
		"first_name": "Jane",
		"last_name":  "Doe",
		"role":       float64(1),
		"confirmed":  true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("created", data["status"])
	user := data["user"].(map[string]any)
	s.Equal(float64(77), user["bc_customer_id"])
}

// --- b2b/companies/extra_fields + update_catalog + attachments ---

func (s *B2BCompanyToolsSuite) TestCompanyExtraFieldsList() {
	s.mockBC.EXPECT().ListB2BCompanyExtraFields(gomock.Any(), gomock.Any()).Return([]bigcommerce.B2BExtraFieldDef{
		{FieldName: "License No", FieldType: "2", IsRequired: true},
	}, nil)

	res, err := s.callTool("b2b/companies/extra_fields", map[string]any{})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal(float64(1), data["total"])
}

func (s *B2BCompanyToolsSuite) TestCompanyCreateWithExtraFieldsPreview() {
	s.expectSingleChannelStore()
	res, err := s.callTool("b2b/companies/create", map[string]any{
		"company_name":      "Acme Corp",
		"company_email":     "info@acme.com",
		"company_phone":     "5555550100",
		"company_country":   "US",
		"admin_email":       "admin@acme.com",
		"admin_first_name":  "Admin",
		"admin_last_name":   "User",
		"extra_fields_json": `[{"fieldName":"License No","fieldValue":"12345"}]`,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
}

func (s *B2BCompanyToolsSuite) TestCompanyUpdateCatalogConfirmed() {
	s.mockBC.EXPECT().UpdateB2BCompanyCatalog(gomock.Any(), 42, "7").Return(nil)

	res, err := s.callTool("b2b/companies/update_catalog", map[string]any{
		"company_id": float64(42),
		"catalog_id": "7",
		"confirmed":  true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("updated", data["status"])
}

func (s *B2BCompanyToolsSuite) TestAttachmentListReturnsAttachments() {
	s.mockBC.EXPECT().ListB2BCompanyAttachments(gomock.Any(), 42).Return([]bigcommerce.B2BAttachment{
		{ID: "abc-uuid", AttachmentFile: "https://cdn.example.com/file.pdf"},
	}, nil)

	res, err := s.callTool("b2b/companies/attachments/list", map[string]any{"company_id": float64(42)})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal(float64(1), data["total"])
}

func (s *B2BCompanyToolsSuite) TestAttachmentAddPreviewThenUpload() {
	fp := filepath.Join(s.uploadDir, "purchase_order.pdf")
	s.Require().NoError(os.WriteFile(fp, []byte("%PDF-1.7 test"), 0o600))

	// Preview (no confirm) must not call the API.
	prev, err := s.callTool("b2b/companies/attachments/add", map[string]any{
		"company_id": float64(42),
		"file_path":  "purchase_order.pdf",
	})
	s.NoError(err)
	pd := s.parseJSON(prev)
	s.Equal("preview", pd["status"])
	s.Equal("purchase_order.pdf", pd["file_name"])

	// Confirm → uploads.
	s.mockBC.EXPECT().AddB2BCompanyAttachment(gomock.Any(), 42, "purchase_order.pdf", gomock.Any()).
		Return(&bigcommerce.B2BAttachment{ID: "att-uuid", AttachmentFile: "https://cdn.example.com/po.pdf"}, nil)
	res, err := s.callTool("b2b/companies/attachments/add", map[string]any{
		"company_id": float64(42),
		"file_path":  "purchase_order.pdf",
		"confirmed":  true,
	})
	s.NoError(err)
	s.False(res.IsError)
	s.Equal("uploaded", s.parseJSON(res)["status"])
}

func (s *B2BCompanyToolsSuite) TestAttachmentAddRejectsMissingFile() {
	res, err := s.callTool("b2b/companies/attachments/add", map[string]any{
		"company_id": float64(42),
		"file_path":  "no-such-file-xyz.pdf",
		"confirmed":  true,
	})
	s.NoError(err)
	s.True(res.IsError)
}

func (s *B2BCompanyToolsSuite) TestAttachmentAddFailsWhenUploadDirectoryNotConfigured() {
	tools := b2b.NewCompanyTools(s.mockBC, s.mockDeleter, session.NewStore(60*time.Second), "")
	reg := discovery.NewRegistry()
	reg.RegisterCategory("b2b/companies/attachments", "Company attachments")
	tools.RegisterTools(reg)
	def := reg.GetTool("b2b/companies/attachments/add")
	s.Require().NotNil(def)

	res, err := def.Handler(context.Background(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "b2b/companies/attachments/add",
			Arguments: map[string]any{
				"company_id": float64(42),
				"file_path":  "purchase_order.pdf",
			},
		},
	})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(res.Content[0].(mcp.TextContent).Text, "BC_UPLOAD_DIR")
}

func (s *B2BCompanyToolsSuite) TestAttachmentAddRejectsAbsolutePathWithoutEchoingIt() {
	sensitivePath := filepath.Join(s.uploadDir, "sensitive-customer-name.pdf")
	s.Require().NoError(os.WriteFile(sensitivePath, []byte("secret"), 0o600))

	res, err := s.callTool("b2b/companies/attachments/add", map[string]any{
		"company_id": float64(42),
		"file_path":  sensitivePath,
	})
	s.NoError(err)
	s.True(res.IsError)
	text := res.Content[0].(mcp.TextContent).Text
	s.NotContains(text, sensitivePath)
	s.NotContains(text, s.uploadDir)
}

func (s *B2BCompanyToolsSuite) TestAttachmentAddRejectsTraversal() {
	res, err := s.callTool("b2b/companies/attachments/add", map[string]any{
		"company_id": float64(42),
		"file_path":  "../outside.pdf",
	})
	s.NoError(err)
	s.True(res.IsError)
}

func (s *B2BCompanyToolsSuite) TestAttachmentAddRejectsSymlinkEscape() {
	outsideDir := s.T().TempDir()
	outsideFile := filepath.Join(outsideDir, "outside.pdf")
	s.Require().NoError(os.WriteFile(outsideFile, []byte("secret"), 0o600))
	s.Require().NoError(os.Symlink(outsideFile, filepath.Join(s.uploadDir, "escape.pdf")))

	res, err := s.callTool("b2b/companies/attachments/add", map[string]any{
		"company_id": float64(42),
		"file_path":  "escape.pdf",
	})
	s.NoError(err)
	s.True(res.IsError)
}

func (s *B2BCompanyToolsSuite) TestAttachmentAddRejectsDirectory() {
	s.Require().NoError(os.Mkdir(filepath.Join(s.uploadDir, "folder"), 0o700))

	res, err := s.callTool("b2b/companies/attachments/add", map[string]any{
		"company_id": float64(42),
		"file_path":  "folder",
	})
	s.NoError(err)
	s.True(res.IsError)
}

func (s *B2BCompanyToolsSuite) TestAttachmentAddRejectsFileOverTenMegabytes() {
	file, err := os.Create(filepath.Join(s.uploadDir, "large.pdf"))
	s.Require().NoError(err)
	s.Require().NoError(file.Truncate(10*1024*1024 + 1))
	s.Require().NoError(file.Close())

	res, err := s.callTool("b2b/companies/attachments/add", map[string]any{
		"company_id": float64(42),
		"file_path":  "large.pdf",
	})
	s.NoError(err)
	s.True(res.IsError)
	s.Contains(res.Content[0].(mcp.TextContent).Text, "10MB")
}

func (s *B2BCompanyToolsSuite) TestAttachmentDeleteConfirmed() {
	s.mockBC.EXPECT().DeleteB2BCompanyAttachment(gomock.Any(), 42, "abc-uuid").Return(nil)

	res, err := s.callTool("b2b/companies/attachments/delete", map[string]any{
		"company_id":    float64(42),
		"attachment_id": "abc-uuid",
		"confirmed":     true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("deleted", data["status"])
}

// --- b2b/companies/users/get + get_by_customer ---

func (s *B2BCompanyToolsSuite) TestUserGetReturnsUser() {
	u := bigcommerce.B2BUser{ID: 7, CompanyID: 42, Email: "buyer@acme.com", Role: 1,
		ExtraFields: []bigcommerce.B2BExtraField{{FieldName: "PO", FieldValue: "123"}}}
	s.mockBC.EXPECT().GetB2BUser(gomock.Any(), 7).Return(&u, nil)
	s.mockDeleter.EXPECT().SearchCustomers(gomock.Any(), map[string]string{
		"email:in": "buyer@acme.com",
	}).Return([]bigcommerce.Customer{{ID: 51, Email: "buyer@acme.com"}}, nil)

	res, err := s.callTool("b2b/companies/users/get", map[string]any{"user_id": float64(7)})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	user := data["user"].(map[string]any)
	s.Equal("buyer@acme.com", user["email"])
	s.Equal(float64(51), user["bc_customer_id"])
	s.NotNil(user["extra_fields"])
}

func (s *B2BCompanyToolsSuite) TestUserGetByCustomerReturnsUser() {
	u := bigcommerce.B2BUser{ID: 7, CompanyID: 42, Email: "buyer@acme.com", Role: 1, BCCustomerID: 51}
	s.mockBC.EXPECT().GetB2BUserByCustomerID(gomock.Any(), 51).Return(&u, nil)

	res, err := s.callTool("b2b/companies/users/get_by_customer", map[string]any{"bc_customer_id": float64(51)})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	user := data["user"].(map[string]any)
	s.Equal(float64(51), user["bc_customer_id"])
}

func (s *B2BCompanyToolsSuite) TestUserGetByCustomerFillsBCCustomerIDWhenOmitted() {
	u := bigcommerce.B2BUser{ID: 7, CompanyID: 42, Email: "buyer@acme.com", Role: 1}
	s.mockBC.EXPECT().GetB2BUserByCustomerID(gomock.Any(), 51).Return(&u, nil)

	res, err := s.callTool("b2b/companies/users/get_by_customer", map[string]any{"bc_customer_id": float64(51)})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	user := data["user"].(map[string]any)
	s.Equal(float64(51), user["bc_customer_id"])
}

// --- b2b/companies/users/bulk_create ---

func (s *B2BCompanyToolsSuite) TestUserBulkCreatePreview() {
	s.expectSingleChannelStore()
	res, err := s.callTool("b2b/companies/users/bulk_create", map[string]any{
		"users_json": `[{"company_id":42,"email":"a@acme.com","first_name":"A","last_name":"One","role":1},{"company_id":42,"email":"b@acme.com","first_name":"B","last_name":"Two","role":2}]`,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
	s.Equal(float64(2), data["count"])
}

func (s *B2BCompanyToolsSuite) TestUserBulkCreateConfirmed() {
	s.expectSingleChannelStore()
	s.mockBC.EXPECT().BulkCreateB2BUsers(gomock.Any(), gomock.Any()).Return([]bigcommerce.B2BNewUserID{
		{UserID: 1, BCID: 101},
		{UserID: 2, BCID: 102},
	}, nil)

	res, err := s.callTool("b2b/companies/users/bulk_create", map[string]any{
		"users_json": `[{"company_id":42,"email":"a@acme.com","first_name":"A","last_name":"One","role":1},{"company_id":42,"email":"b@acme.com","first_name":"B","last_name":"Two","role":2}]`,
		"confirmed":  true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("created", data["status"])
	s.Equal(float64(2), data["count"])
}

func (s *B2BCompanyToolsSuite) TestUserBulkCreateRejectsOverTen() {
	rows := make([]string, 11)
	for i := range rows {
		rows[i] = `{"company_id":42,"email":"x@acme.com","first_name":"X","last_name":"Y","role":2}`
	}
	res, err := s.callTool("b2b/companies/users/bulk_create", map[string]any{
		"users_json": "[" + strings.Join(rows, ",") + "]",
		"confirmed":  true,
	})
	s.NoError(err)
	s.True(res.IsError)
}

// --- b2b/companies/users/extra_fields ---

func (s *B2BCompanyToolsSuite) TestUserExtraFieldsList() {
	s.mockBC.EXPECT().ListB2BUserExtraFields(gomock.Any(), gomock.Any()).Return([]bigcommerce.B2BExtraFieldDef{
		{FieldName: "PO Number", FieldType: "0", IsRequired: true},
	}, nil)

	res, err := s.callTool("b2b/companies/users/extra_fields", map[string]any{})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal(float64(1), data["total"])
}

// --- b2b/companies/addresses/list ---

func (s *B2BCompanyToolsSuite) TestAddressListReturnsAddresses() {
	s.mockBC.EXPECT().ListB2BAddresses(gomock.Any(), "companyId=42").Return([]bigcommerce.B2BAddress{
		{AddressID: 1, CompanyID: "42", AddressLine1: "123 Main St", City: "NYC", CountryName: "US", IsBilling: true},
	}, nil)

	res, err := s.callTool("b2b/companies/addresses/list", map[string]any{"company_id": float64(42)})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal(float64(1), data["total"])
}

// --- b2b/companies/addresses/create ---

func (s *B2BCompanyToolsSuite) TestAddressCreatePreview() {
	res, err := s.callTool("b2b/companies/addresses/create", map[string]any{
		"company_id":    float64(42),
		"address_line1": "123 Main St",
		"city":          "New York",
		"country":       "US",
		"is_billing":    true,
	})
	s.NoError(err)
	data := s.parseJSON(res)
	s.Equal("preview", data["status"])
}

func (s *B2BCompanyToolsSuite) TestAddressCreateConfirmed() {
	a := bigcommerce.B2BAddress{AddressID: 5, CompanyID: "42", AddressLine1: "123 Main St", City: "New York", CountryName: "US"}
	s.mockBC.EXPECT().CreateB2BAddress(gomock.Any(), gomock.Any()).Return(&a, nil)

	res, err := s.callTool("b2b/companies/addresses/create", map[string]any{
		"company_id":    float64(42),
		"address_line1": "123 Main St",
		"city":          "New York",
		"country":       "US",
		"confirmed":     true,
	})
	s.NoError(err)
	s.False(res.IsError)
	data := s.parseJSON(res)
	s.Equal("created", data["status"])
}
