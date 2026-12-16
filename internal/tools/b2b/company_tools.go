package b2b

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/middleware"
	"github.com/roel-c/bc-admin-mcp/internal/session"
	"github.com/roel-c/bc-admin-mcp/internal/tools/shared"
)

// CompanyTools provides MCP tool handlers for B2B Edition companies,
// users, and addresses via the B2B Edition Management REST API.
type CompanyTools struct {
	bc        B2BCompanyAPI
	customers BCCustomerManager
	checkout  QuoteCheckoutAPI
	cache     *session.Store
	uploadDir string
	// sleepFn overrides context-aware sleep used by B2B order-index retries.
	// Nil uses the real timer; tests inject a no-op for fast retries.
	sleepFn func(context.Context, time.Duration) error
}

// NewCompanyTools constructs a CompanyTools handler. customers is used by the
// company delete flow to clean up linked BC customer accounts; it may be nil,
// in which case that cleanup is skipped. uploadDir confines attachment uploads
// to relative paths beneath the configured directory; an empty value disables
// uploads.
func NewCompanyTools(bc B2BCompanyAPI, customers BCCustomerManager, cache *session.Store, uploadDir string) *CompanyTools {
	return &CompanyTools{bc: bc, customers: customers, cache: cache, uploadDir: uploadDir}
}

// SetCheckoutAPI wires cart/checkout/order helpers required by
// b2b/quotes/convert_to_order. Pass the store Management API client.
func (ct *CompanyTools) SetCheckoutAPI(api QuoteCheckoutAPI) {
	ct.checkout = api
}

// SetSleepForTest replaces the sleep used by B2B order-index retries. Intended for unit tests only.
func (ct *CompanyTools) SetSleepForTest(fn func(context.Context, time.Duration) error) {
	ct.sleepFn = fn
}

// RegisterTools wires all B2B Phase B1 tools into the discovery registry.
func (ct *CompanyTools) RegisterTools(reg *discovery.Registry) {
	ct.registerCompanyTools(reg)
	ct.registerUserTools(reg)
	ct.registerAddressTools(reg)
	ct.registerBatchTools(reg)
	ct.registerRoleTools(reg)
	ct.registerPermissionTools(reg)
	ct.registerHierarchyTools(reg)
	ct.registerChannelTools(reg)
	ct.registerOrderTools(reg)
	ct.registerInvoiceTools(reg)
	ct.registerQuoteTools(reg)
	ct.registerPaymentTools(reg)
	ct.registerPaymentRecordTools(reg)
	ct.registerSalesStaffTools(reg)
	ct.registerSuperAdminTools(reg)
	ct.registerShoppingListTools(reg)
}

// ============================================================
// Company tools
// ============================================================

func (ct *CompanyTools) registerCompanyTools(reg *discovery.Registry) {
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/list",
		Tier:    middleware.TierR0,
		Summary: "List B2B company accounts with optional status/name filters",
		Tool: mcp.NewTool("b2b_companies_list",
			mcp.WithDescription("List B2B Edition company accounts. Filter by status (0=pending, 1=approved, 2=rejected, 3=inactive), name, email, or date range."),
			mcp.WithNumber("status", mcp.Description("Filter by status: 0=pending, 1=approved, 2=rejected, 3=inactive.")),
			mcp.WithString("company_name", mcp.Description("Filter by company name (partial match).")),
			mcp.WithString("email", mcp.Description("Filter by company email.")),
		),
		Handler: ct.handleCompanyList,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/get",
		Tier:    middleware.TierR0,
		Summary: "Get full details for a single B2B company account by ID",
		Tool: mcp.NewTool("b2b_companies_get",
			mcp.WithDescription("Get a B2B Edition company account by its companyId."),
			mcp.WithNumber("company_id", mcp.Description("Company ID"), mcp.Required()),
		),
		Handler: ct.handleCompanyGet,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/create",
		Tier:    middleware.TierR1,
		Summary: "Create a new B2B company account with an initial admin user",
		Tool: mcp.NewTool("b2b_companies_create",
			mcp.WithDescription("Create a B2B company account. Also creates the admin user unless bc_customer_id is provided to link an existing BC customer. Required by the B2B API: company_name, company_email, company_phone, company_country, admin_first_name, admin_last_name, admin_email. On multi-storefront stores channel_ids is REQUIRED (rejected if omitted) because B2B Edition otherwise picks its own default storefront, and a company's storefront can only be corrected afterwards per user (b2b/companies/users/update channel_ids). Pass the storefront channelId(s) from b2b/channels/list. Preview → confirm."),
			mcp.WithString("company_name", mcp.Description("Company name"), mcp.Required()),
			mcp.WithString("company_email", mcp.Description("Company contact email."), mcp.Required()),
			mcp.WithString("company_phone", mcp.Description("Company phone number."), mcp.Required()),
			mcp.WithString("company_country", mcp.Description("Country: full name or ISO2 code (e.g. US)."), mcp.Required()),
			mcp.WithString("company_address1", mcp.Description("Address line 1.")),
			mcp.WithString("company_city", mcp.Description("City.")),
			mcp.WithString("company_state", mcp.Description("State or province.")),
			mcp.WithString("company_zip", mcp.Description("Zip/postal code.")),
			mcp.WithString("admin_email", mcp.Description("Admin user email. Required unless bc_customer_id is provided."), mcp.Required()),
			mcp.WithString("admin_first_name", mcp.Description("Admin first name."), mcp.Required()),
			mcp.WithString("admin_last_name", mcp.Description("Admin last name."), mcp.Required()),
			mcp.WithNumber("bc_customer_id", mcp.Description("Link existing BC customer as admin instead of creating a new user.")),
			mcp.WithNumber("customer_group_id", mcp.Description("BigCommerce customer group ID to assign (Independent Companies behavior only — see b2b/companies/get's bc_group_id). Controls the company's buyer catalog visibility/pricing. Omit to use the store's default group; pass 0 for no group. Ignored on legacy Dependent Companies stores, which auto-provision their own group instead.")),
			mcp.WithNumber("origin_channel_id", mcp.Description("MSF: storefront channel ID designated as the Company admin's origin channel.")),
			mcp.WithArray("channel_ids", mcp.Description("Storefront channelIds (not B2B's internal id) where buyers can access this Company's Buyer Portal. Required on multi-storefront stores; pass only the intended channel(s)."), mcp.Items(map[string]any{"type": "number"})),
			mcp.WithString("extra_fields_json", mcp.Description(`Optional JSON array of custom fields: [{"fieldName":"License No","fieldValue":"12345"}]. Use b2b/companies/extra_fields to discover required fields.`)),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to create the company.")),
		),
		Handler: ct.handleCompanyCreate,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/bulk_create",
		Tier:    middleware.TierR1,
		Summary: "Create up to 10 B2B company accounts in one call",
		Tool: mcp.NewTool("b2b_companies_bulk_create",
			mcp.WithDescription("Create up to 10 B2B company accounts (each with an admin user) via POST /companies/bulk. Provide companies_json: a JSON array of company objects with the same required fields as b2b/companies/create. One preview covers the whole batch. Preview → confirm."),
			mcp.WithString("companies_json", mcp.Description(`JSON array (max 10): [{"company_name":"Acme","company_email":"a@b.com","company_phone":"555","company_country":"US","admin_first_name":"A","admin_last_name":"B","admin_email":"admin@b.com","origin_channel_id":1,"channel_ids":[1]}]`), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to create the companies.")),
		),
		Handler: ct.handleCompanyBulkCreate,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/update",
		Tier:    middleware.TierR1,
		Summary: "Update a B2B company's profile fields (preview then confirm)",
		Tool: mcp.NewTool("b2b_companies_update",
			mcp.WithDescription("Update a B2B company's name, contact info, address, or customer group. Preview → confirm."),
			mcp.WithNumber("company_id", mcp.Description("Company ID"), mcp.Required()),
			mcp.WithString("company_name", mcp.Description("New company name.")),
			mcp.WithString("company_email", mcp.Description("New contact email.")),
			mcp.WithString("company_phone", mcp.Description("New phone.")),
			mcp.WithString("company_address1", mcp.Description("New address line 1.")),
			mcp.WithString("company_city", mcp.Description("New city.")),
			mcp.WithString("company_state", mcp.Description("New state.")),
			mcp.WithString("company_country", mcp.Description("New country.")),
			mcp.WithString("company_zip", mcp.Description("New zip code.")),
			mcp.WithString("description", mcp.Description("Company description.")),
			mcp.WithNumber("customer_group_id", mcp.Description("Reassign the company's BigCommerce customer group (Independent Companies behavior only). Pass 0 to unassign (default catalog/pricing). Not supported on legacy Dependent Companies stores — a company's group there is one-to-one and immutable after creation.")),
			mcp.WithString("extra_fields_json", mcp.Description(`Optional JSON array of custom fields: [{"fieldName":"License No","fieldValue":"12345"}].`)),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to apply.")),
		),
		Handler: ct.handleCompanyUpdate,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/set_status",
		Tier:    middleware.TierR2,
		Summary: "Approve, reject, or deactivate a B2B company account",
		Tool: mcp.NewTool("b2b_companies_set_status",
			mcp.WithDescription("Change a B2B company's lifecycle status. Actions: approved, rejected, inactive, active. Preview → confirm."),
			mcp.WithNumber("company_id", mcp.Description("Company ID"), mcp.Required()),
			mcp.WithString("action",
				mcp.Description("Status action: approved, rejected, inactive, active."),
				mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to apply.")),
		),
		Handler: ct.handleCompanySetStatus,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/delete",
		Tier:    middleware.TierR3,
		Summary: "Permanently delete a B2B company account, its users, and linked BC customers",
		Tool: mcp.NewTool("b2b_companies_delete",
			mcp.WithDescription("Permanently delete a B2B company account. This also removes all associated buyer portal users, and by default deletes the linked BigCommerce customer accounts of those users (which BC otherwise leaves orphaned). Set delete_bc_customers=false to keep the BC customer records. Preview → confirm."),
			mcp.WithNumber("company_id", mcp.Description("Company ID"), mcp.Required()),
			mcp.WithBoolean("delete_bc_customers", mcp.Description("Also delete the linked BigCommerce customer accounts of this company's users. Defaults to true.")),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to delete permanently.")),
		),
		Handler: ct.handleCompanyDelete,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/extra_fields",
		Tier:    middleware.TierR0,
		Summary: "List extra-field definitions configured for companies",
		Tool: mcp.NewTool("b2b_companies_extra_fields",
			mcp.WithDescription("List the extra-field (custom field) definitions configured for B2B Edition companies. Use this to discover required fields before creating companies. fieldType: 0=text, 1=multiline, 2=number, 3=dropdown."),
			mcp.WithNumber("limit", mcp.Description("Max results (default 10).")),
			mcp.WithNumber("offset", mcp.Description("Results to skip (default 0).")),
		),
		Handler: ct.handleCompanyExtraFields,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/update_catalog",
		Tier:    middleware.TierR2,
		Summary: "Assign a price list / catalog to a company",
		Tool: mcp.NewTool("b2b_companies_update_catalog",
			mcp.WithDescription("Assign a price list / catalog to a company (PUT /companies/{id}/catalog). Note: this is read-only for stores using Independent Companies behavior and will be rejected there. Preview → confirm."),
			mcp.WithNumber("company_id", mcp.Description("Company ID"), mcp.Required()),
			mcp.WithString("catalog_id", mcp.Description("Catalog / price list ID to assign."), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to apply.")),
		),
		Handler: ct.handleCompanyUpdateCatalog,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/attachments/list",
		Tier:    middleware.TierR0,
		Summary: "List files attached to a company account",
		Tool: mcp.NewTool("b2b_companies_attachments_list",
			mcp.WithDescription("List file attachments on a B2B Edition company account."),
			mcp.WithNumber("company_id", mcp.Description("Company ID"), mcp.Required()),
		),
		Handler: ct.handleAttachmentList,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/attachments/add",
		Tier:    middleware.TierR1,
		Summary: "Upload a local file as an attachment on a company account",
		Tool: mcp.NewTool("b2b_companies_attachments_add",
			mcp.WithDescription("Upload a file from the server's configured upload directory to a B2B Edition company account. The file appears in the Attachments tab of the company's backend record. Max 10MB. Preview → confirm."),
			mcp.WithNumber("company_id", mcp.Description("Company ID"), mcp.Required()),
			mcp.WithString("file_path", mcp.Description("Relative path under the configured BC_UPLOAD_DIR (e.g. purchase_orders/purchase_order.pdf)."), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to upload.")),
		),
		Handler: ct.handleAttachmentAdd,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/attachments/delete",
		Tier:    middleware.TierR2,
		Summary: "Delete a file attachment from a company account",
		Tool: mcp.NewTool("b2b_companies_attachments_delete",
			mcp.WithDescription("Delete a file attachment from a B2B Edition company account. Preview → confirm."),
			mcp.WithNumber("company_id", mcp.Description("Company ID"), mcp.Required()),
			mcp.WithString("attachment_id", mcp.Description("Attachment ID (UUID) from attachments/list"), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to delete.")),
		),
		Handler: ct.handleAttachmentDelete,
	})
}

// ---- company handlers ----

func (ct *CompanyTools) handleCompanyList(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	params := url.Values{}
	if v, ok := args["status"].(float64); ok {
		params.Set("companyStatus", fmt.Sprintf("%d", int(v)))
	}
	if v, ok := args["company_name"].(string); ok && v != "" {
		params.Set("companyName", v)
	}
	if v, ok := args["email"].(string); ok && v != "" {
		params.Set("companyEmail", v)
	}

	companies, err := ct.bc.ListB2BCompanies(ctx, params.Encode())
	if err != nil {
		return shared.ToolError("failed to list B2B companies: %v", err), nil
	}
	views := make([]map[string]any, len(companies))
	for i, co := range companies {
		views[i] = companyView(co)
	}
	return shared.ToolJSON(map[string]any{"total": len(companies), "companies": views})
}

func (ct *CompanyTools) handleCompanyGet(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	co, err := ct.bc.GetB2BCompany(ctx, id)
	if err != nil {
		return shared.ToolError("failed to get B2B company %d: %v", id, err), nil
	}
	view := companyView(*co)
	// A company has no storefront field of its own; the Companies page
	// "Storefront" column is derived from its users' channelList, so report
	// the same union here. Best-effort: omitted if the user lookup fails.
	if users, uerr := ct.bc.ListB2BUsers(ctx, fmt.Sprintf("companyId=%d", id)); uerr == nil {
		view["storefronts"] = storefrontsFromUsers(users)
		view["storefronts_note"] = "Derived from this company's users' B2B channelList. To move a company to another storefront, update each user with b2b/companies/users/update channel_ids."
	}
	return shared.ToolJSON(map[string]any{"company": view})
}

func (ct *CompanyTools) handleCompanyCreate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	name, ok := args["company_name"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return shared.ToolError("company_name is required"), nil
	}

	payload := bigcommerce.B2BCompanyCreate{CompanyName: name}
	if v, ok := args["company_email"].(string); ok {
		payload.CompanyEmail = v
	}
	if v, ok := args["company_phone"].(string); ok {
		payload.CompanyPhone = v
	}
	if v, ok := args["company_address1"].(string); ok {
		payload.AddressLine1 = v
	}
	if v, ok := args["company_city"].(string); ok {
		payload.City = v
	}
	if v, ok := args["company_state"].(string); ok {
		payload.State = v
	}
	if v, ok := args["company_country"].(string); ok {
		payload.Country = v
	}
	if v, ok := args["company_zip"].(string); ok {
		payload.ZipCode = v
	}
	if v, ok := args["admin_email"].(string); ok {
		payload.AdminEmail = v
	}
	if v, ok := args["admin_first_name"].(string); ok {
		payload.AdminFirstName = v
	}
	if v, ok := args["admin_last_name"].(string); ok {
		payload.AdminLastName = v
	}
	if v, ok := args["bc_customer_id"].(float64); ok && v > 0 {
		payload.BCCustomerID = int(v)
	}
	if v, ok := args["customer_group_id"].(float64); ok {
		n := int(v)
		if n < 0 {
			return shared.ToolError("customer_group_id must be >= 0"), nil
		}
		payload.CustomerGroupID = &n
	}
	if v, ok := args["origin_channel_id"].(float64); ok && v > 0 {
		payload.OriginChannelID = int(v)
	}
	if ids, err := parseB2BChannelIDsArg(args, "channel_ids"); err != nil {
		return shared.ToolError("%s", err.Error()), nil
	} else if len(ids) > 0 {
		payload.ChannelIDs = ids
	}
	if ef, eerr := parseB2BExtraFieldsJSON(args, "extra_fields_json"); eerr != nil {
		return shared.ToolError("%s", eerr.Error()), nil
	} else {
		payload.ExtraFields = ef
	}

	// Required fields per the BigCommerce B2B Edition API (POST /companies):
	// companyName, companyEmail, companyPhone, country, adminFirstName,
	// adminLastName, adminEmail. Enforcing them here yields a clear error
	// instead of an opaque BC 422.
	// https://docs.bigcommerce.com/developer/learn/courses/b2b-core/company/rest-company-management
	if payload.AdminEmail == "" {
		return shared.ToolError("admin_email is required (use the BC customer's email when providing bc_customer_id)"), nil
	}
	if payload.CompanyPhone == "" {
		return shared.ToolError("company_phone is required"), nil
	}
	if payload.CompanyEmail == "" {
		return shared.ToolError("company_email is required by the B2B API"), nil
	}
	if payload.Country == "" {
		return shared.ToolError("company_country is required by the B2B API (full country name or ISO2 code, e.g. \"US\")"), nil
	}
	if payload.AdminFirstName == "" || payload.AdminLastName == "" {
		return shared.ToolError("admin_first_name and admin_last_name are required by the B2B API"), nil
	}

	if err := ct.validateChannelSelection(ctx, "b2b/companies/create", payload.ChannelIDs, payload.OriginChannelID); err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":  "preview",
			"action":  "create_b2b_company",
			"payload": payload,
			"message": fmt.Sprintf("Will create B2B company %q. Pass confirmed=true.", name),
		})
	}

	co, err := ct.bc.CreateB2BCompany(ctx, payload)
	if err != nil {
		return shared.ToolError("failed to create B2B company: %v", err), nil
	}
	// The B2B create response is sparse (essentially just the id). Re-fetch the
	// full record so the caller gets a useful confirmation. Fall back to the
	// sparse view if the re-fetch fails.
	if co != nil && co.CompanyID > 0 {
		if full, gerr := ct.bc.GetB2BCompany(ctx, co.CompanyID); gerr == nil && full != nil {
			co = full
		}
	}
	result := map[string]any{"status": "created", "company": companyView(*co)}
	if len(payload.ChannelIDs) > 0 && co != nil && co.CompanyID > 0 {
		// Verify what actually landed on the B2B side — a requested channel
		// that B2B Edition did not honour is otherwise invisible.
		if users, uerr := ct.bc.ListB2BUsers(ctx, fmt.Sprintf("companyId=%d", co.CompanyID)); uerr == nil {
			result["storefronts"] = storefrontsFromUsers(users)
			if bad := channelMismatches(users, payload.ChannelIDs); len(bad) > 0 {
				result["channel_warning"] = fmt.Sprintf("Requested channel_ids %v but these users are on different storefronts. Fix with b2b/companies/users/update channel_ids.", payload.ChannelIDs)
				result["channel_mismatches"] = bad
			}
		}
	}
	return shared.ToolJSON(result)
}

const maxCompanyBulkCreate = 10

func (ct *CompanyTools) handleCompanyBulkCreate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	raw, _ := args["companies_json"].(string)
	if strings.TrimSpace(raw) == "" {
		return shared.ToolError("companies_json is required (a JSON array of company objects)"), nil
	}
	payloads, err := parseB2BCompanyBatch(raw)
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	if len(payloads) == 0 {
		return shared.ToolError("companies_json must contain at least one company"), nil
	}
	if len(payloads) > maxCompanyBulkCreate {
		return shared.ToolError("companies_json: maximum %d companies per call", maxCompanyBulkCreate), nil
	}
	for i, p := range payloads {
		if strings.TrimSpace(p.CompanyName) == "" {
			return shared.ToolError("companies_json[%d]: company_name is required", i), nil
		}
		if strings.TrimSpace(p.CompanyEmail) == "" || strings.TrimSpace(p.CompanyPhone) == "" || strings.TrimSpace(p.Country) == "" {
			return shared.ToolError("companies_json[%d]: company_email, company_phone, and company_country are required", i), nil
		}
		if strings.TrimSpace(p.AdminEmail) == "" || strings.TrimSpace(p.AdminFirstName) == "" || strings.TrimSpace(p.AdminLastName) == "" {
			return shared.ToolError("companies_json[%d]: admin_email, admin_first_name, and admin_last_name are required", i), nil
		}
		if err := ct.validateChannelSelection(ctx, fmt.Sprintf("companies_json[%d]", i), p.ChannelIDs, p.OriginChannelID); err != nil {
			return shared.ToolError("%s", err.Error()), nil
		}
	}

	if !middleware.IsConfirmedFromArgs(args) {
		names := make([]string, len(payloads))
		for i, p := range payloads {
			names[i] = p.CompanyName
		}
		return shared.ToolJSON(map[string]any{
			"status":         "preview",
			"action":         "bulk_create_b2b_companies",
			"count":          len(payloads),
			"company_names":  names,
			"payload":        payloads,
			"message":        fmt.Sprintf("Will create %d B2B company account(s) in one call. Pass confirmed=true.", len(payloads)),
		})
	}

	ids, err := ct.bc.BulkCreateB2BCompanies(ctx, payloads)
	if err != nil {
		return shared.ToolError("failed to bulk create B2B companies: %v", err), nil
	}
	views := make([]map[string]any, 0, len(ids))
	for i, id := range ids {
		item := map[string]any{"company_id": id}
		if i < len(payloads) {
			item["company_name"] = payloads[i].CompanyName
			item["admin_email"] = payloads[i].AdminEmail
		}
		if full, gerr := ct.bc.GetB2BCompany(ctx, id); gerr == nil && full != nil {
			item["company"] = companyView(*full)
		}
		views = append(views, item)
	}
	return shared.ToolJSON(map[string]any{"status": "created", "count": len(views), "created": views})
}

func (ct *CompanyTools) handleCompanyUpdate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	patch := bigcommerce.B2BCompanyUpdate{}
	hasField := false
	if v, ok := args["company_name"].(string); ok && v != "" {
		patch.CompanyName = v
		hasField = true
	}
	if v, ok := args["company_email"].(string); ok && v != "" {
		patch.CompanyEmail = v
		hasField = true
	}
	if v, ok := args["company_phone"].(string); ok && v != "" {
		patch.CompanyPhone = v
		hasField = true
	}
	if v, ok := args["company_address1"].(string); ok && v != "" {
		patch.AddressLine1 = v
		hasField = true
	}
	if v, ok := args["company_city"].(string); ok && v != "" {
		patch.City = v
		hasField = true
	}
	if v, ok := args["company_state"].(string); ok && v != "" {
		patch.State = v
		hasField = true
	}
	if v, ok := args["company_country"].(string); ok && v != "" {
		patch.Country = v
		hasField = true
	}
	if v, ok := args["company_zip"].(string); ok && v != "" {
		patch.ZipCode = v
		hasField = true
	}
	if v, ok := args["description"].(string); ok && v != "" {
		patch.Description = v
		hasField = true
	}
	if v, ok := args["customer_group_id"].(float64); ok {
		n := int(v)
		if n < 0 {
			return shared.ToolError("customer_group_id must be >= 0"), nil
		}
		patch.CustomerGroupID = &n
		hasField = true
	}
	if ef, eerr := parseB2BExtraFieldsJSON(args, "extra_fields_json"); eerr != nil {
		return shared.ToolError("%s", eerr.Error()), nil
	} else if len(ef) > 0 {
		patch.ExtraFields = ef
		hasField = true
	}
	if !hasField {
		return shared.ToolError("at least one field must be provided"), nil
	}

	cacheKey := fmt.Sprintf("b2b_company:%d", id)
	current, err := session.CacheOrFetch(ct.cache.ForContext(ctx), cacheKey, func() (*bigcommerce.B2BCompany, error) {
		return ct.bc.GetB2BCompany(ctx, id)
	})
	if err != nil {
		return shared.ToolError("failed to fetch company %d: %v", id, err), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":       "preview",
			"action":       "update_b2b_company",
			"company_id":   id,
			"current_name": current.CompanyName,
			"patch":        patch,
			"message":      "Pass confirmed=true to apply.",
		})
	}

	ct.cache.ForContext(ctx).Delete(cacheKey)
	updated, err := ct.bc.UpdateB2BCompany(ctx, id, patch)
	if err != nil {
		return shared.ToolError("failed to update B2B company %d: %v", id, err), nil
	}
	// Like create, the B2B update response is sparse (e.g. a customerGroupId
	// change comes back with bc_group_id still 0 and most other fields
	// blank) — re-fetch so the caller gets a confirmation that actually
	// reflects the new state. Fall back to the sparse view if it fails.
	if updated != nil {
		if full, gerr := ct.bc.GetB2BCompany(ctx, id); gerr == nil && full != nil {
			updated = full
		}
	}
	return shared.ToolJSON(map[string]any{"status": "updated", "company": companyView(*updated)})
}

func (ct *CompanyTools) handleCompanySetStatus(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	action, ok := args["action"].(string)
	if !ok || strings.TrimSpace(action) == "" {
		return shared.ToolError("action is required (approved/rejected/inactive/active)"), nil
	}

	validActions := map[string]bool{"approved": true, "rejected": true, "inactive": true, "active": true}
	if !validActions[strings.ToLower(action)] {
		return shared.ToolError("invalid action %q; must be one of: approved, rejected, inactive, active", action), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":     "preview",
			"action":     "set_b2b_company_status",
			"company_id": id,
			"new_status": action,
			"message":    fmt.Sprintf("Will set company %d status to %q. Pass confirmed=true.", id, action),
		})
	}

	updated, err := ct.bc.SetB2BCompanyStatus(ctx, id, action)
	if err != nil {
		return shared.ToolError("failed to set company %d status: %v", id, err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "updated", "company": companyView(*updated)})
}

func (ct *CompanyTools) handleCompanyDelete(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	// Default to cleaning up the linked BC customer accounts. Deleting the B2B
	// company alone leaves them orphaned in the store.
	deleteBCCustomers := true
	if v, ok := args["delete_bc_customers"].(bool); ok {
		deleteBCCustomers = v
	}
	// Without a customer deleter wired in we cannot perform the cleanup.
	if ct.customers == nil {
		deleteBCCustomers = false
	}

	cacheKey := fmt.Sprintf("b2b_company:%d", id)
	co, err := session.CacheOrFetch(ct.cache.ForContext(ctx), cacheKey, func() (*bigcommerce.B2BCompany, error) {
		return ct.bc.GetB2BCompany(ctx, id)
	})
	if err != nil {
		return shared.ToolError("failed to fetch company %d: %v", id, err), nil
	}

	// Resolve the linked BC customer accounts up front so both the preview and
	// the confirm step operate on the same set. Company users must be listed
	// before the company is deleted.
	var linkedCustomers []map[string]any
	var bcCustomerIDs []int
	var usersLookupErr string
	if deleteBCCustomers {
		params := url.Values{}
		params.Set("companyId", fmt.Sprintf("%d", id))
		users, uerr := ct.bc.ListB2BUsers(ctx, params.Encode())
		if uerr != nil {
			usersLookupErr = uerr.Error()
		}

		// B2B list/get often omit bcCustomerId (esp. company-create admins);
		// enrichUsersWithBCCustomerIDs resolves links via email in one query.
		users = ct.enrichUsersWithBCCustomerIDs(ctx, users)

		seen := map[int]bool{}
		roleLabel := map[int]string{0: "admin", 1: "senior_buyer", 2: "junior_buyer"}
		for _, u := range users {
			cid := u.BCCustomerID
			if cid <= 0 || seen[cid] {
				continue
			}
			seen[cid] = true
			bcCustomerIDs = append(bcCustomerIDs, cid)
			linkedCustomers = append(linkedCustomers, map[string]any{
				"bc_customer_id": cid,
				"email":          u.Email,
				"name":           strings.TrimSpace(u.FirstName + " " + u.LastName),
				"role_label":     roleLabel[u.Role],
			})
		}
	}

	if !middleware.IsConfirmedFromArgs(args) {
		preview := map[string]any{
			"status":              "preview",
			"action":              "delete_b2b_company",
			"company_id":          id,
			"company_name":        co.CompanyName,
			"delete_bc_customers": deleteBCCustomers,
			"linked_bc_customers": linkedCustomers,
		}
		msg := fmt.Sprintf("Will permanently delete company %q (ID %d) and all its buyer-portal users.", co.CompanyName, id)
		if deleteBCCustomers {
			if len(bcCustomerIDs) > 0 {
				msg += fmt.Sprintf(" It will ALSO permanently delete %d linked BigCommerce customer account(s): %s.", len(bcCustomerIDs), shared.JoinInts(bcCustomerIDs))
			} else {
				msg += " No linked BigCommerce customer accounts were found to delete."
			}
		} else {
			msg += " Linked BigCommerce customer accounts will be kept."
		}
		if usersLookupErr != "" {
			preview["users_lookup_error"] = usersLookupErr
			msg += " (Warning: could not list company users, so linked customers may be incomplete.)"
		}
		preview["message"] = msg + " Pass confirmed=true."
		return shared.ToolJSON(preview)
	}

	ct.cache.ForContext(ctx).Delete(cacheKey)
	if err := ct.bc.DeleteB2BCompany(ctx, id); err != nil {
		return shared.ToolError("failed to delete company %d: %v", id, err), nil
	}

	result := map[string]any{"status": "deleted", "company_id": id}
	if deleteBCCustomers && len(bcCustomerIDs) > 0 {
		result["bc_customer_ids"] = bcCustomerIDs
		if err := ct.customers.DeleteCustomers(ctx, bcCustomerIDs); err != nil {
			// The company is already gone; surface the customer-cleanup failure
			// rather than masking it as a full success.
			result["status"] = "partial_success"
			result["bc_customers_deleted"] = false
			result["bc_customer_delete_error"] = err.Error()
			result["message"] = fmt.Sprintf("Company %d deleted, but failed to delete %d linked BC customer(s): %v", id, len(bcCustomerIDs), err)
		} else {
			result["bc_customers_deleted"] = true
			result["message"] = fmt.Sprintf("Company %d and %d linked BC customer account(s) deleted.", id, len(bcCustomerIDs))
		}
	}
	return shared.ToolJSON(result)
}

func (ct *CompanyTools) handleCompanyExtraFields(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	params := url.Values{}
	if v, ok := args["limit"].(float64); ok && v > 0 {
		params.Set("limit", fmt.Sprintf("%d", int(v)))
	}
	if v, ok := args["offset"].(float64); ok && v >= 0 {
		params.Set("offset", fmt.Sprintf("%d", int(v)))
	}
	defs, err := ct.bc.ListB2BCompanyExtraFields(ctx, params.Encode())
	if err != nil {
		return shared.ToolError("failed to list B2B company extra fields: %v", err), nil
	}
	return shared.ToolJSON(map[string]any{"total": len(defs), "extra_fields": defs})
}

func (ct *CompanyTools) handleCompanyUpdateCatalog(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	catalogID, _ := args["catalog_id"].(string)
	if strings.TrimSpace(catalogID) == "" {
		return shared.ToolError("catalog_id is required"), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":     "preview",
			"action":     "update_b2b_company_catalog",
			"company_id": id,
			"catalog_id": catalogID,
			"message":    fmt.Sprintf("Will assign catalog %q to company %d. (Rejected on Independent Companies behavior stores.) Pass confirmed=true.", catalogID, id),
		})
	}

	if err := ct.bc.UpdateB2BCompanyCatalog(ctx, id, catalogID); err != nil {
		return shared.ToolError("failed to update company %d catalog: %v", id, err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "updated", "company_id": id, "catalog_id": catalogID})
}

func (ct *CompanyTools) handleAttachmentList(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	attachments, err := ct.bc.ListB2BCompanyAttachments(ctx, id)
	if err != nil {
		return shared.ToolError("failed to list company %d attachments: %v", id, err), nil
	}
	return shared.ToolJSON(map[string]any{"total": len(attachments), "attachments": attachments})
}

// maxB2BAttachmentBytes is the B2B Edition attachment upload limit (10MB).
const maxB2BAttachmentBytes = 10 * 1024 * 1024

func (ct *CompanyTools) handleAttachmentAdd(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	filePath, _ := args["file_path"].(string)
	if strings.TrimSpace(filePath) == "" {
		return shared.ToolError("file_path is required"), nil
	}

	resolvedPath, info, resolveErr := ct.resolveAttachmentPath(filePath)
	if resolveErr != nil {
		return shared.ToolError("%s", resolveErr.Error()), nil
	}
	fileName := filepath.Base(resolvedPath)

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":     "preview",
			"action":     "add_b2b_company_attachment",
			"company_id": id,
			"file_name":  fileName,
			"size_bytes": info.Size(),
			"message":    fmt.Sprintf("Will upload %q (%d bytes) to company %d's attachments. Pass confirmed=true.", fileName, info.Size(), id),
		})
	}

	data, readErr := shared.ReadUploadFile(resolvedPath, maxB2BAttachmentBytes, "the B2B attachment limit of 10MB")
	if readErr != nil {
		return shared.ToolError("%s", readErr.Error()), nil
	}
	a, err := ct.bc.AddB2BCompanyAttachment(ctx, id, fileName, data)
	if err != nil {
		return shared.ToolError("failed to upload attachment to company %d: %v", id, err), nil
	}
	return shared.ToolJSON(map[string]any{
		"status":     "uploaded",
		"company_id": id,
		"file_name":  fileName,
		"attachment": a,
	})
}

func (ct *CompanyTools) resolveAttachmentPath(filePath string) (string, os.FileInfo, error) {
	return shared.ResolveUploadPath(ct.uploadDir, filePath, maxB2BAttachmentBytes, "the B2B attachment limit of 10MB")
}

func (ct *CompanyTools) handleAttachmentDelete(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	attachmentID, _ := args["attachment_id"].(string)
	if strings.TrimSpace(attachmentID) == "" {
		return shared.ToolError("attachment_id is required"), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":        "preview",
			"action":        "delete_b2b_company_attachment",
			"company_id":    id,
			"attachment_id": attachmentID,
			"message":       fmt.Sprintf("Will delete attachment %s from company %d. Pass confirmed=true.", attachmentID, id),
		})
	}

	if err := ct.bc.DeleteB2BCompanyAttachment(ctx, id, attachmentID); err != nil {
		return shared.ToolError("failed to delete attachment %s: %v", attachmentID, err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "deleted", "company_id": id, "attachment_id": attachmentID})
}

// ============================================================
// User tools
// ============================================================

func (ct *CompanyTools) registerUserTools(reg *discovery.Registry) {
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/users/list",
		Tier:    middleware.TierR0,
		Summary: "List buyer portal users for a company or across all companies",
		Tool: mcp.NewTool("b2b_companies_users_list",
			mcp.WithDescription("List B2B Edition buyer portal users. Filter by company, role, or email. Responses include bc_customer_id; when B2B Edition omits it (common for company-create admins), the tool resolves it via email so you can use it directly as cart/order customer_id."),
			mcp.WithNumber("company_id", mcp.Description("Filter by company ID.")),
			mcp.WithNumber("role", mcp.Description("Filter by role: 0=admin, 1=senior buyer, 2=junior buyer.")),
			mcp.WithString("email", mcp.Description("Filter by email address.")),
		),
		Handler: ct.handleUserList,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/users/create",
		Tier:    middleware.TierR1,
		Summary: "Create a buyer portal user and assign them to a company",
		Tool: mcp.NewTool("b2b_companies_users_create",
			mcp.WithDescription("Create a B2B buyer portal user. Roles: 0=admin, 1=senior buyer, 2=junior buyer. On MSF stores, pass channel_ids (required by the B2B API) and optional origin_channel_id to scope storefront access. Preview → confirm."),
			mcp.WithNumber("company_id", mcp.Description("Company ID to assign the user to"), mcp.Required()),
			mcp.WithString("email", mcp.Description("User email address"), mcp.Required()),
			mcp.WithString("first_name", mcp.Description("First name"), mcp.Required()),
			mcp.WithString("last_name", mcp.Description("Last name"), mcp.Required()),
			mcp.WithNumber("role", mcp.Description("Role: 0=admin, 1=senior buyer, 2=junior buyer"), mcp.Required()),
			mcp.WithString("phone", mcp.Description("Phone number.")),
			mcp.WithNumber("bc_customer_id", mcp.Description("Link an existing BC customer ID instead of creating a new account.")),
			mcp.WithNumber("origin_channel_id", mcp.Description("MSF: originating storefront channel ID for this user.")),
			mcp.WithArray("channel_ids", mcp.Description("MSF: storefront channel IDs this user can log in to and do business on. Required by B2B Edition Create Company User; pass only the intended channel(s)."), mcp.Items(map[string]any{"type": "number"})),
			mcp.WithString("extra_fields_json", mcp.Description(`Optional JSON array of custom fields: [{"fieldName":"PO Number","fieldValue":"123"}]. Use b2b/companies/users/extra_fields to discover required fields.`)),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to create the user.")),
		),
		Handler: ct.handleUserCreate,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/users/update",
		Tier:    middleware.TierR1,
		Summary: "Update a buyer portal user's name, phone, role, or storefront channels",
		Tool: mcp.NewTool("b2b_companies_users_update",
			mcp.WithDescription("Update a B2B buyer portal user's profile, role, or storefront access. channel_ids REPLACES the storefronts the user can log in to and is the only way to move an existing account to a different storefront: a company's storefronts are derived from its users, and companies/update has no channel field. Changing the BigCommerce customer's channel_ids (customers/update) does NOT change this. Preview → confirm."),
			mcp.WithNumber("user_id", mcp.Description("User ID"), mcp.Required()),
			mcp.WithString("first_name", mcp.Description("New first name.")),
			mcp.WithString("last_name", mcp.Description("New last name.")),
			mcp.WithString("phone", mcp.Description("New phone.")),
			mcp.WithNumber("role", mcp.Description("New role: 0=admin, 1=senior buyer, 2=junior buyer.")),
			mcp.WithArray("channel_ids", mcp.Description("Storefront channelIds (not B2B's internal id) the user can log in to; replaces the current list. Use b2b/channels/list for valid values."), mcp.Items(map[string]any{"type": "number"})),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to apply.")),
		),
		Handler: ct.handleUserUpdate,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/users/delete",
		Tier:    middleware.TierR2,
		Summary: "Remove a buyer portal user from the B2B Edition portal",
		Tool: mcp.NewTool("b2b_companies_users_delete",
			mcp.WithDescription("Remove a user from the B2B Edition buyer portal. Their BC customer account is not deleted. Preview → confirm."),
			mcp.WithNumber("user_id", mcp.Description("User ID"), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to remove the user.")),
		),
		Handler: ct.handleUserDelete,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/users/get",
		Tier:    middleware.TierR0,
		Summary: "Get a single buyer portal user by B2B user ID (includes extra fields)",
		Tool: mcp.NewTool("b2b_companies_users_get",
			mcp.WithDescription("Get a B2B Edition user by their B2B userId. Unlike list, this includes the user's extra fields. bc_customer_id is enriched via email when B2B Edition omits it."),
			mcp.WithNumber("user_id", mcp.Description("B2B user ID"), mcp.Required()),
		),
		Handler: ct.handleUserGet,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/users/get_by_customer",
		Tier:    middleware.TierR0,
		Summary: "Get the buyer portal user linked to a BigCommerce customer ID",
		Tool: mcp.NewTool("b2b_companies_users_get_by_customer",
			mcp.WithDescription("Get the B2B Edition user linked to a BigCommerce customer ID. Useful to resolve the B2B user (and its company) from a core BC customer. Always returns bc_customer_id set to the requested ID. Returns not-found if no B2B user is linked."),
			mcp.WithNumber("bc_customer_id", mcp.Description("BigCommerce customer ID (not the B2B userId)"), mcp.Required()),
		),
		Handler: ct.handleUserGetByCustomer,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/users/bulk_create",
		Tier:    middleware.TierR1,
		Summary: "Create up to 10 buyer portal users in one call",
		Tool: mcp.NewTool("b2b_companies_users_bulk_create",
			mcp.WithDescription("Create up to 10 B2B Edition users at once. Provide users_json: a JSON array of user objects, each with company_id, email, first_name, last_name, role (0=admin,1=senior,2=junior), and optional phone, bc_customer_id, origin_channel_id, channel_ids, extra_fields. Preview → confirm."),
			mcp.WithString("users_json", mcp.Description(`JSON array (max 10): [{"company_id":1,"email":"a@b.com","first_name":"A","last_name":"B","role":1,"phone":"","bc_customer_id":0,"origin_channel_id":1,"channel_ids":[1],"extra_fields":[{"fieldName":"PO","fieldValue":"123"}]}]. Use catalog/channels/list (and b2b/channels/list for B2B) to resolve the store's actual channel IDs before passing them.`), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to create the users.")),
		),
		Handler: ct.handleUserBulkCreate,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/users/extra_fields",
		Tier:    middleware.TierR0,
		Summary: "List extra-field definitions configured for company users",
		Tool: mcp.NewTool("b2b_companies_users_extra_fields",
			mcp.WithDescription("List the extra-field (custom field) definitions configured for B2B Edition users. Use this to discover required fields before creating users. fieldType: 0=text, 1=multiline, 2=number, 3=dropdown."),
			mcp.WithNumber("limit", mcp.Description("Max results (default 10).")),
			mcp.WithNumber("offset", mcp.Description("Results to skip (default 0).")),
		),
		Handler: ct.handleUserExtraFields,
	})
}

// ---- user handlers ----

func (ct *CompanyTools) handleUserList(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	params := url.Values{}
	if v, ok := args["company_id"].(float64); ok && v > 0 {
		params.Set("companyId", fmt.Sprintf("%d", int(v)))
	}
	if v, ok := args["role"].(float64); ok {
		params.Set("roles", fmt.Sprintf("%d", int(v)))
	}
	if v, ok := args["email"].(string); ok && v != "" {
		params.Set("email", v)
	}

	users, err := ct.bc.ListB2BUsers(ctx, params.Encode())
	if err != nil {
		return shared.ToolError("failed to list B2B users: %v", err), nil
	}
	users = ct.enrichUsersWithBCCustomerIDs(ctx, users)
	views := make([]map[string]any, len(users))
	for i, u := range users {
		views[i] = userView(u)
	}
	return shared.ToolJSON(map[string]any{"total": len(users), "users": views})
}

func (ct *CompanyTools) handleUserCreate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	cid, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	email, _ := args["email"].(string)
	if strings.TrimSpace(email) == "" {
		return shared.ToolError("email is required"), nil
	}
	firstName, _ := args["first_name"].(string)
	lastName, _ := args["last_name"].(string)
	roleRaw, hasRole := args["role"].(float64)
	if !hasRole {
		return shared.ToolError("role is required (0=admin, 1=senior buyer, 2=junior buyer)"), nil
	}

	payload := bigcommerce.B2BUserCreate{
		CompanyID: cid,
		Email:     email,
		FirstName: firstName,
		LastName:  lastName,
		Role:      int(roleRaw),
	}
	if v, ok := args["phone"].(string); ok {
		payload.PhoneNumber = v
	}
	if v, ok := args["bc_customer_id"].(float64); ok && v > 0 {
		payload.BCCustomerID = int(v)
	}
	if v, ok := args["origin_channel_id"].(float64); ok && v > 0 {
		payload.OriginChannelID = int(v)
	}
	if ids, err := parseB2BChannelIDsArg(args, "channel_ids"); err != nil {
		return shared.ToolError("%s", err.Error()), nil
	} else if len(ids) > 0 {
		payload.ChannelIDs = ids
	}
	extraFields, err := parseB2BExtraFieldsJSON(args, "extra_fields_json")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	payload.ExtraFields = extraFields

	if err := ct.validateChannelSelection(ctx, "b2b/companies/users/create", payload.ChannelIDs, payload.OriginChannelID); err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":  "preview",
			"action":  "create_b2b_user",
			"payload": payload,
			"message": fmt.Sprintf("Will create B2B user %s for company %d. Pass confirmed=true.", email, cid),
		})
	}

	u, err := ct.bc.CreateB2BUser(ctx, payload)
	if err != nil {
		return shared.ToolError("failed to create B2B user: %v", err), nil
	}
	if len(payload.ChannelIDs) > 0 && len(u.ChannelList) == 0 && u.ID > 0 {
		// The create response is sparse; re-fetch to see the stored channelList.
		if full, gerr := ct.bc.GetB2BUser(ctx, u.ID); gerr == nil && full != nil {
			u = full
		}
	}
	enriched := ct.enrichUsersWithBCCustomerIDs(ctx, []bigcommerce.B2BUser{*u})
	result := map[string]any{"status": "created", "user": userView(enriched[0])}
	if bad := channelMismatches(enriched, payload.ChannelIDs); len(bad) > 0 {
		result["channel_warning"] = fmt.Sprintf("Requested channel_ids %v but the user is on %v. Fix with b2b/companies/users/update channel_ids.", payload.ChannelIDs, bad[0]["channel_ids"])
	}
	return shared.ToolJSON(result)
}

func (ct *CompanyTools) handleUserUpdate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	uid, err := shared.ReadPositiveInt(args, "user_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	patch := bigcommerce.B2BUserUpdate{}
	hasField := false
	if v, ok := args["first_name"].(string); ok && v != "" {
		patch.FirstName = v
		hasField = true
	}
	if v, ok := args["last_name"].(string); ok && v != "" {
		patch.LastName = v
		hasField = true
	}
	if v, ok := args["phone"].(string); ok && v != "" {
		patch.PhoneNumber = v
		hasField = true
	}
	if v, ok := args["role"].(float64); ok {
		r := int(v)
		patch.Role = &r
		hasField = true
	}
	if ids, perr := parseB2BChannelIDsArg(args, "channel_ids"); perr != nil {
		return shared.ToolError("%s", perr.Error()), nil
	} else if _, present := args["channel_ids"]; present {
		if len(ids) == 0 {
			return shared.ToolError("channel_ids must contain at least one channelId (it replaces the user's storefront access)"), nil
		}
		if verr := ct.validateChannelSelection(ctx, "b2b/companies/users/update", ids, 0); verr != nil {
			return shared.ToolError("%s", verr.Error()), nil
		}
		patch.ChannelIDs = ids
		hasField = true
	}
	if !hasField {
		return shared.ToolError("at least one field must be provided"), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		preview := map[string]any{
			"status":  "preview",
			"action":  "update_b2b_user",
			"user_id": uid,
			"patch":   patch,
			"message": "Pass confirmed=true to apply.",
		}
		if len(patch.ChannelIDs) > 0 {
			if cur, gerr := ct.bc.GetB2BUser(ctx, uid); gerr == nil && cur != nil {
				preview["current_channel_ids"] = userChannelIDs(*cur)
			}
			preview["message"] = "channel_ids REPLACES the user's storefront access. Pass confirmed=true to apply."
		}
		return shared.ToolJSON(preview)
	}

	u, err := ct.bc.UpdateB2BUser(ctx, uid, patch)
	if err != nil {
		return shared.ToolError("failed to update B2B user %d: %v", uid, err), nil
	}
	result := map[string]any{"status": "updated"}
	if len(patch.ChannelIDs) > 0 {
		// Re-read: the PUT response may not carry channelList, and B2B Edition
		// can silently keep the old value. Report what is actually stored.
		if full, gerr := ct.bc.GetB2BUser(ctx, uid); gerr == nil && full != nil {
			u = full
		}
		if bad := channelMismatches([]bigcommerce.B2BUser{*u}, patch.ChannelIDs); len(bad) > 0 {
			result["channel_warning"] = fmt.Sprintf("Requested channel_ids %v but the user is on %v after the update.", patch.ChannelIDs, bad[0]["channel_ids"])
		}
	}
	result["user"] = userView(*u)
	return shared.ToolJSON(result)
}

func (ct *CompanyTools) handleUserDelete(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	uid, err := shared.ReadPositiveInt(args, "user_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":  "preview",
			"action":  "delete_b2b_user",
			"user_id": uid,
			"message": fmt.Sprintf("Will remove user %d from the B2B buyer portal. Their BC customer account is not deleted. Pass confirmed=true.", uid),
		})
	}

	if err := ct.bc.DeleteB2BUser(ctx, uid); err != nil {
		return shared.ToolError("failed to delete B2B user %d: %v", uid, err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "deleted", "user_id": uid})
}

func (ct *CompanyTools) handleUserGet(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	uid, err := shared.ReadPositiveInt(args, "user_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	u, err := ct.bc.GetB2BUser(ctx, uid)
	if err != nil {
		return shared.ToolError("failed to get B2B user %d: %v", uid, err), nil
	}
	enriched := ct.enrichUsersWithBCCustomerIDs(ctx, []bigcommerce.B2BUser{*u})
	return shared.ToolJSON(map[string]any{"user": userView(enriched[0])})
}

func (ct *CompanyTools) handleUserGetByCustomer(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	cid, err := shared.ReadPositiveInt(args, "bc_customer_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	u, err := ct.bc.GetB2BUserByCustomerID(ctx, cid)
	if err != nil {
		return shared.ToolError("failed to get B2B user for BC customer %d: %v", cid, err), nil
	}
	// The lookup path already identifies the BC customer; fill it when the
	// B2B response omits bcCustomerId/bcId (common on this endpoint).
	if u.BCCustomerID <= 0 {
		u.BCCustomerID = cid
	}
	return shared.ToolJSON(map[string]any{"user": userView(*u)})
}

func (ct *CompanyTools) handleUserBulkCreate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	raw, _ := args["users_json"].(string)
	if strings.TrimSpace(raw) == "" {
		return shared.ToolError("users_json is required (a JSON array of user objects)"), nil
	}
	payloads, err := parseB2BUserBatch(raw)
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	if len(payloads) == 0 {
		return shared.ToolError("users_json must contain at least one user"), nil
	}
	if len(payloads) > 10 {
		return shared.ToolError("users_json exceeds the B2B API max of 10 users per call (got %d)", len(payloads)), nil
	}
	for i, p := range payloads {
		if p.CompanyID <= 0 {
			return shared.ToolError("users_json[%d]: company_id is required", i), nil
		}
		if strings.TrimSpace(p.Email) == "" {
			return shared.ToolError("users_json[%d]: email is required", i), nil
		}
		if err := ct.validateChannelSelection(ctx, fmt.Sprintf("users_json[%d]", i), p.ChannelIDs, p.OriginChannelID); err != nil {
			return shared.ToolError("%s", err.Error()), nil
		}
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":  "preview",
			"action":  "bulk_create_b2b_users",
			"count":   len(payloads),
			"payload": payloads,
			"message": fmt.Sprintf("Will create %d B2B user(s). Pass confirmed=true.", len(payloads)),
		})
	}

	created, err := ct.bc.BulkCreateB2BUsers(ctx, payloads)
	if err != nil {
		return shared.ToolError("failed to bulk create B2B users: %v", err), nil
	}
	// The bulk endpoint returns only {userId, bcId} pairs, so echo the emails
	// from the request alongside the new IDs for a useful confirmation.
	views := make([]map[string]any, 0, len(created))
	for i, c := range created {
		v := map[string]any{"user_id": c.UserID, "bc_customer_id": c.BCID}
		if i < len(payloads) {
			v["email"] = payloads[i].Email
		}
		views = append(views, v)
	}
	return shared.ToolJSON(map[string]any{"status": "created", "count": len(views), "created": views})
}

func (ct *CompanyTools) handleUserExtraFields(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	params := url.Values{}
	if v, ok := args["limit"].(float64); ok && v > 0 {
		params.Set("limit", fmt.Sprintf("%d", int(v)))
	}
	if v, ok := args["offset"].(float64); ok && v >= 0 {
		params.Set("offset", fmt.Sprintf("%d", int(v)))
	}
	defs, err := ct.bc.ListB2BUserExtraFields(ctx, params.Encode())
	if err != nil {
		return shared.ToolError("failed to list B2B user extra fields: %v", err), nil
	}
	return shared.ToolJSON(map[string]any{"total": len(defs), "extra_fields": defs})
}

// ============================================================
// Address tools
// ============================================================

func (ct *CompanyTools) registerAddressTools(reg *discovery.Registry) {
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/addresses/list",
		Tier:    middleware.TierR0,
		Summary: "List company addresses with optional billing/shipping filters",
		Tool: mcp.NewTool("b2b_companies_addresses_list",
			mcp.WithDescription("List addresses for one or all companies. Filter by company, billing/shipping type, city, country."),
			mcp.WithNumber("company_id", mcp.Description("Filter by company ID.")),
			mcp.WithBoolean("is_billing", mcp.Description("Filter to billing addresses only.")),
			mcp.WithBoolean("is_shipping", mcp.Description("Filter to shipping addresses only.")),
			mcp.WithString("country", mcp.Description("Filter by country.")),
			mcp.WithString("city", mcp.Description("Filter by city.")),
		),
		Handler: ct.handleAddressList,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/addresses/create",
		Tier:    middleware.TierR1,
		Summary: "Add a new address to a B2B company account",
		Tool: mcp.NewTool("b2b_companies_addresses_create",
			mcp.WithDescription("Create an address for a B2B company. Preview → confirm."),
			mcp.WithNumber("company_id", mcp.Description("Company ID"), mcp.Required()),
			mcp.WithString("address_line1", mcp.Description("Address line 1"), mcp.Required()),
			mcp.WithString("city", mcp.Description("City"), mcp.Required()),
			mcp.WithString("country", mcp.Description("Country"), mcp.Required()),
			mcp.WithString("address_line2", mcp.Description("Address line 2.")),
			mcp.WithString("state", mcp.Description("State or province.")),
			mcp.WithString("zip_code", mcp.Description("Zip/postal code.")),
			mcp.WithString("phone", mcp.Description("Phone.")),
			mcp.WithString("label", mcp.Description("Address label (e.g. HQ, Warehouse).")),
			mcp.WithString("first_name", mcp.Description("Contact first name.")),
			mcp.WithString("last_name", mcp.Description("Contact last name.")),
			mcp.WithString("state_code", mcp.Description("2-letter state/province code (e.g. CA, NY, TX). Required by B2B API.")),
			mcp.WithString("country_code", mcp.Description("ISO 2-letter country code (e.g. US, CA). Defaults to US.")),
			mcp.WithBoolean("is_billing", mcp.Description("Mark as billing address.")),
			mcp.WithBoolean("is_shipping", mcp.Description("Mark as shipping address.")),
			mcp.WithBoolean("is_default_billing", mcp.Description("Set as the company's default billing address.")),
			mcp.WithBoolean("is_default_shipping", mcp.Description("Set as the company's default shipping address.")),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to create.")),
		),
		Handler: ct.handleAddressCreate,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/addresses/update",
		Tier:    middleware.TierR1,
		Summary: "Update a B2B company address by ID",
		Tool: mcp.NewTool("b2b_companies_addresses_update",
			mcp.WithDescription("Update a B2B company address. Provide all fields — this is a full PUT, not a patch. Preview → confirm."),
			mcp.WithNumber("address_id", mcp.Description("Address ID"), mcp.Required()),
			mcp.WithNumber("company_id", mcp.Description("Company ID the address belongs to"), mcp.Required()),
			mcp.WithString("address_line1", mcp.Description("Address line 1"), mcp.Required()),
			mcp.WithString("city", mcp.Description("City"), mcp.Required()),
			mcp.WithString("country", mcp.Description("Country"), mcp.Required()),
			mcp.WithString("address_line2", mcp.Description("Address line 2.")),
			mcp.WithString("state", mcp.Description("State or province.")),
			mcp.WithString("state_code", mcp.Description("2-letter state/province code (e.g. CA, NY, TX). Required by B2B API.")),
			mcp.WithString("country_code", mcp.Description("ISO 2-letter country code (e.g. US, CA). Defaults to US.")),
			mcp.WithString("zip_code", mcp.Description("Zip/postal code.")),
			mcp.WithString("phone", mcp.Description("Phone.")),
			mcp.WithString("label", mcp.Description("Label.")),
			mcp.WithString("first_name", mcp.Description("Contact first name.")),
			mcp.WithString("last_name", mcp.Description("Contact last name.")),
			mcp.WithBoolean("is_billing", mcp.Description("Mark as billing address.")),
			mcp.WithBoolean("is_shipping", mcp.Description("Mark as shipping address.")),
			mcp.WithBoolean("is_default_billing", mcp.Description("Set as the default billing address.")),
			mcp.WithBoolean("is_default_shipping", mcp.Description("Set as the default shipping address.")),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to apply.")),
		),
		Handler: ct.handleAddressUpdate,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/addresses/delete",
		Tier:    middleware.TierR2,
		Summary: "Remove an address from a B2B company account",
		Tool: mcp.NewTool("b2b_companies_addresses_delete",
			mcp.WithDescription("Delete a B2B company address. Existing quotes/invoices/orders referencing this address are not affected. Preview → confirm."),
			mcp.WithNumber("address_id", mcp.Description("Address ID"), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to delete.")),
		),
		Handler: ct.handleAddressDelete,
	})
}

// ---- address handlers ----

func (ct *CompanyTools) handleAddressList(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	params := url.Values{}
	if v, ok := args["company_id"].(float64); ok && v > 0 {
		params.Set("companyId", fmt.Sprintf("%d", int(v)))
	}
	if v, ok := args["is_billing"].(bool); ok {
		params.Set("isBilling", fmt.Sprintf("%v", v))
	}
	if v, ok := args["is_shipping"].(bool); ok {
		params.Set("isShipping", fmt.Sprintf("%v", v))
	}
	if v, ok := args["country"].(string); ok && v != "" {
		params.Set("country", v)
	}
	if v, ok := args["city"].(string); ok && v != "" {
		params.Set("city", v)
	}

	addrs, err := ct.bc.ListB2BAddresses(ctx, params.Encode())
	if err != nil {
		return shared.ToolError("failed to list B2B addresses: %v", err), nil
	}
	views := make([]map[string]any, len(addrs))
	for i, a := range addrs {
		views[i] = addressView(a)
	}
	return shared.ToolJSON(map[string]any{"total": len(addrs), "addresses": views})
}

func (ct *CompanyTools) handleAddressCreate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	cid, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	addr1, _ := args["address_line1"].(string)
	city, _ := args["city"].(string)
	country, _ := args["country"].(string)
	if strings.TrimSpace(addr1) == "" || strings.TrimSpace(city) == "" || strings.TrimSpace(country) == "" {
		return shared.ToolError("address_line1, city, and country are required"), nil
	}

	payload := bigcommerce.B2BAddressCreate{
		CompanyID:    cid,
		AddressLine1: addr1,
		City:         city,
		Country:      country,
	}
	if v, ok := args["address_line2"].(string); ok {
		payload.AddressLine2 = v
	}
	if v, ok := args["state"].(string); ok {
		payload.State = v
	}
	if v, ok := args["state_code"].(string); ok {
		payload.StateCode = v
	}
	if v, ok := args["country_code"].(string); ok {
		payload.CountryCode = v
	} else {
		payload.CountryCode = "US"
	}
	if v, ok := args["zip_code"].(string); ok {
		payload.ZipCode = v
	}
	if v, ok := args["phone"].(string); ok {
		payload.PhoneNumber = v
	}
	if v, ok := args["label"].(string); ok {
		payload.Label = v
	}
	if v, ok := args["first_name"].(string); ok {
		payload.FirstName = v
	}
	if v, ok := args["last_name"].(string); ok {
		payload.LastName = v
	}
	if v, ok := args["is_billing"].(bool); ok {
		payload.IsBilling = v
	}
	if v, ok := args["is_shipping"].(bool); ok {
		payload.IsShipping = v
	}
	if v, ok := args["is_default_billing"].(bool); ok {
		payload.IsDefaultBilling = v
	}
	if v, ok := args["is_default_shipping"].(bool); ok {
		payload.IsDefaultShipping = v
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":  "preview",
			"action":  "create_b2b_address",
			"payload": payload,
			"message": "Pass confirmed=true to create the address.",
		})
	}

	a, err := ct.bc.CreateB2BAddress(ctx, payload)
	if err != nil {
		return shared.ToolError("failed to create B2B address: %v", err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "created", "address": addressView(*a)})
}

func (ct *CompanyTools) handleAddressUpdate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	addrID, err := shared.ReadPositiveInt(args, "address_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	cid, err := shared.ReadPositiveInt(args, "company_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	addr1, _ := args["address_line1"].(string)
	city, _ := args["city"].(string)
	country, _ := args["country"].(string)
	if strings.TrimSpace(addr1) == "" || strings.TrimSpace(city) == "" || strings.TrimSpace(country) == "" {
		return shared.ToolError("address_line1, city, and country are required"), nil
	}

	payload := bigcommerce.B2BAddressCreate{CompanyID: cid, AddressLine1: addr1, City: city, Country: country}
	if v, ok := args["address_line2"].(string); ok {
		payload.AddressLine2 = v
	}
	if v, ok := args["state"].(string); ok {
		payload.State = v
	}
	if v, ok := args["state_code"].(string); ok {
		payload.StateCode = v
	}
	if v, ok := args["country_code"].(string); ok {
		payload.CountryCode = v
	} else {
		payload.CountryCode = "US"
	}
	if v, ok := args["zip_code"].(string); ok {
		payload.ZipCode = v
	}
	if v, ok := args["phone"].(string); ok {
		payload.PhoneNumber = v
	}
	if v, ok := args["label"].(string); ok {
		payload.Label = v
	}
	if v, ok := args["first_name"].(string); ok {
		payload.FirstName = v
	}
	if v, ok := args["last_name"].(string); ok {
		payload.LastName = v
	}
	if v, ok := args["is_billing"].(bool); ok {
		payload.IsBilling = v
	}
	if v, ok := args["is_shipping"].(bool); ok {
		payload.IsShipping = v
	}
	if v, ok := args["is_default_billing"].(bool); ok {
		payload.IsDefaultBilling = v
	}
	if v, ok := args["is_default_shipping"].(bool); ok {
		payload.IsDefaultShipping = v
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":     "preview",
			"action":     "update_b2b_address",
			"address_id": addrID,
			"payload":    payload,
			"message":    "Pass confirmed=true to apply.",
		})
	}

	a, err := ct.bc.UpdateB2BAddress(ctx, addrID, payload)
	if err != nil {
		return shared.ToolError("failed to update B2B address %d: %v", addrID, err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "updated", "address": addressView(*a)})
}

func (ct *CompanyTools) handleAddressDelete(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	addrID, err := shared.ReadPositiveInt(args, "address_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		return shared.ToolJSON(map[string]any{
			"status":     "preview",
			"action":     "delete_b2b_address",
			"address_id": addrID,
			"message":    fmt.Sprintf("Will delete address %d. Existing orders/quotes/invoices are not affected. Pass confirmed=true.", addrID),
		})
	}

	if err := ct.bc.DeleteB2BAddress(ctx, addrID); err != nil {
		return shared.ToolError("failed to delete B2B address %d: %v", addrID, err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "deleted", "address_id": addrID})
}

// ============================================================
// View helpers
// ============================================================

func companyView(co bigcommerce.B2BCompany) map[string]any {
	statusLabel := map[int]string{0: "pending", 1: "approved", 2: "rejected", 3: "inactive"}
	v := map[string]any{
		"company_id":     co.CompanyID,
		"company_name":   co.CompanyName,
		"company_email":  co.CompanyEmail,
		"company_phone":  co.CompanyPhone,
		"company_status": co.CompanyStatus,
		"status_label":   statusLabel[co.CompanyStatus],
		"city":           co.City,
		"state":          co.State,
		"country":        co.Country,
		"bc_group_id":    co.BCGroupID,
		"bc_group_name":  co.BCGroupName,
		"created_at":     co.CreatedAt,
		"updated_at":     co.UpdatedAt,
	}
	if co.AddressLine1 != "" {
		v["address_line1"] = co.AddressLine1
	}
	if co.ParentCompany != nil && co.ParentCompany.ID != nil {
		v["parent_company_id"] = *co.ParentCompany.ID
	}
	return v
}

func userView(u bigcommerce.B2BUser) map[string]any {
	roleLabel := map[int]string{0: "admin", 1: "senior_buyer", 2: "junior_buyer"}
	v := map[string]any{
		"id":             u.ID,
		"company_id":     u.CompanyID,
		"email":          u.Email,
		"first_name":     u.FirstName,
		"last_name":      u.LastName,
		"phone":          u.PhoneNumber,
		"role":           u.Role,
		"role_label":     roleLabel[u.Role],
		"bc_customer_id": u.BCCustomerID,
		"created_at":     u.CreatedAt,
	}
	if len(u.ExtraFields) > 0 {
		v["extra_fields"] = u.ExtraFields
	}
	if len(u.ChannelList) > 0 {
		chs := make([]map[string]any, len(u.ChannelList))
		for i, ch := range u.ChannelList {
			chs[i] = map[string]any{"channel_id": ch.ChannelID, "name": ch.ChannelName}
		}
		v["channels"] = chs
	}
	return v
}

// enrichUsersWithBCCustomerIDs fills BCCustomerID when B2B Edition omits it
// (common for company-create admins and list/get responses). Resolves missing
// IDs by matching emails against the core customer store in one SearchCustomers
// call. Best-effort: leaves IDs at 0 when customers is nil or lookup fails.
func (ct *CompanyTools) enrichUsersWithBCCustomerIDs(ctx context.Context, users []bigcommerce.B2BUser) []bigcommerce.B2BUser {
	if len(users) == 0 || ct.customers == nil {
		return users
	}
	var emails []string
	for _, u := range users {
		if u.BCCustomerID <= 0 && strings.TrimSpace(u.Email) != "" {
			emails = append(emails, u.Email)
		}
	}
	if len(emails) == 0 {
		return users
	}
	custs, err := ct.customers.SearchCustomers(ctx, map[string]string{
		"email:in": strings.Join(emails, ","),
	})
	if err != nil {
		return users
	}
	emailToID := make(map[string]int, len(custs))
	for _, cu := range custs {
		if cu.ID > 0 {
			emailToID[strings.ToLower(strings.TrimSpace(cu.Email))] = cu.ID
		}
	}
	out := make([]bigcommerce.B2BUser, len(users))
	copy(out, users)
	for i := range out {
		if out[i].BCCustomerID > 0 {
			continue
		}
		if id := emailToID[strings.ToLower(strings.TrimSpace(out[i].Email))]; id > 0 {
			out[i].BCCustomerID = id
		}
	}
	return out
}

// b2bCompanyBatchItem is the per-row shape accepted by companies_json in
// b2b/companies/bulk_create.
type b2bCompanyBatchItem struct {
	CompanyName     string `json:"company_name"`
	CompanyEmail    string `json:"company_email"`
	CompanyPhone    string `json:"company_phone"`
	CompanyAddress1 string `json:"company_address1"`
	CompanyCity     string `json:"company_city"`
	CompanyState    string `json:"company_state"`
	CompanyCountry  string `json:"company_country"`
	CompanyZip      string `json:"company_zip"`
	AdminEmail      string `json:"admin_email"`
	AdminFirstName  string `json:"admin_first_name"`
	AdminLastName   string `json:"admin_last_name"`
	BCCustomerID    int    `json:"bc_customer_id"`
	CustomerGroupID *int   `json:"customer_group_id"`
	OriginChannelID int    `json:"origin_channel_id"`
	ChannelIDs      []int  `json:"channel_ids"`
}

func parseB2BCompanyBatch(raw string) ([]bigcommerce.B2BCompanyCreate, error) {
	var items []b2bCompanyBatchItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, fmt.Errorf("invalid companies_json: %v", err)
	}
	out := make([]bigcommerce.B2BCompanyCreate, len(items))
	for i, it := range items {
		out[i] = bigcommerce.B2BCompanyCreate{
			CompanyName:     it.CompanyName,
			CompanyEmail:    it.CompanyEmail,
			CompanyPhone:    it.CompanyPhone,
			AddressLine1:    it.CompanyAddress1,
			City:            it.CompanyCity,
			State:           it.CompanyState,
			Country:         it.CompanyCountry,
			ZipCode:         it.CompanyZip,
			AdminEmail:      it.AdminEmail,
			AdminFirstName:  it.AdminFirstName,
			AdminLastName:   it.AdminLastName,
			BCCustomerID:    it.BCCustomerID,
			CustomerGroupID: it.CustomerGroupID,
			OriginChannelID: it.OriginChannelID,
			ChannelIDs:      it.ChannelIDs,
		}
	}
	return out, nil
}

// b2bUserBatchItem is the per-row shape accepted by users_json in
// b2b/companies/users/bulk_create.
type b2bUserBatchItem struct {
	CompanyID       int                         `json:"company_id"`
	Email           string                      `json:"email"`
	FirstName       string                      `json:"first_name"`
	LastName        string                      `json:"last_name"`
	Phone           string                      `json:"phone"`
	Role            int                         `json:"role"`
	BCCustomerID    int                         `json:"bc_customer_id"`
	OriginChannelID int                         `json:"origin_channel_id"`
	ChannelIDs      []int                       `json:"channel_ids"`
	ExtraFields     []bigcommerce.B2BExtraField `json:"extra_fields"`
}

func parseB2BUserBatch(raw string) ([]bigcommerce.B2BUserCreate, error) {
	var items []b2bUserBatchItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, fmt.Errorf("invalid users_json: %v", err)
	}
	out := make([]bigcommerce.B2BUserCreate, len(items))
	for i, it := range items {
		out[i] = bigcommerce.B2BUserCreate{
			CompanyID:       it.CompanyID,
			Email:           it.Email,
			FirstName:       it.FirstName,
			LastName:        it.LastName,
			PhoneNumber:     it.Phone,
			Role:            it.Role,
			BCCustomerID:    it.BCCustomerID,
			OriginChannelID: it.OriginChannelID,
			ChannelIDs:      it.ChannelIDs,
			ExtraFields:     it.ExtraFields,
		}
	}
	return out, nil
}

// parseB2BChannelIDsArg reads an optional channel_ids array of positive integers
// from MCP tool args. Omitted or empty returns nil (caller decides whether
// that is allowed). Non-numeric or non-positive entries are rejected.
func parseB2BChannelIDsArg(args map[string]any, key string) ([]int, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil, nil
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an array of positive integers", key)
	}
	out := make([]int, 0, len(arr))
	for i, v := range arr {
		f, ok := v.(float64)
		if !ok || f != float64(int(f)) || int(f) <= 0 {
			return nil, fmt.Errorf("%s[%d] must be a positive integer", key, i)
		}
		out = append(out, int(f))
	}
	return out, nil
}

// parseB2BExtraFieldsJSON parses an extra_fields_json argument (a JSON array of
// {"fieldName","fieldValue"} objects) into extra-field values.
func parseB2BExtraFieldsJSON(args map[string]any, key string) ([]bigcommerce.B2BExtraField, error) {
	raw, ok := args[key].(string)
	if !ok || strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var fields []bigcommerce.B2BExtraField
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return nil, fmt.Errorf("invalid %s: %v", key, err)
	}
	return fields, nil
}

func addressView(a bigcommerce.B2BAddress) map[string]any {
	return map[string]any{
		"address_id":          a.AddressID,
		"company_id":          a.CompanyID.String(),
		"label":               a.Label,
		"first_name":          a.FirstName,
		"last_name":           a.LastName,
		"address_line1":       a.AddressLine1,
		"address_line2":       a.AddressLine2,
		"city":                a.City,
		"state":               a.StateName,
		"state_code":          a.StateCode,
		"country":             a.CountryName,
		"country_code":        a.CountryCode,
		"zip_code":            a.ZipCode,
		"is_billing":          a.IsBilling,
		"is_shipping":         a.IsShipping,
		"is_default_billing":  a.IsDefaultBilling,
		"is_default_shipping": a.IsDefaultShipping,
	}
}
