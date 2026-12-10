package b2b

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/middleware"
	"github.com/roel-c/bc-admin-mcp/internal/tools/shared"
)

// registerBatchTools registers the bulk company update and bulk address
// create tools (both capped at 10 rows by B2B Edition).
func (ct *CompanyTools) registerBatchTools(reg *discovery.Registry) {
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/bulk_update",
		Tier:    middleware.TierR2,
		Summary: "Update profile fields on up to 10 B2B companies in one call",
		Tool: mcp.NewTool("b2b_companies_bulk_update",
			mcp.WithDescription(`Update up to 10 B2B companies via PUT /companies/bulk. companies_json is a JSON array; each object needs company_id plus at least one of: company_name, company_email, company_phone, company_address1, company_address2, company_city, company_state (full name), company_country (full name or ISO2), company_zip, description, customer_group_id, extra_fields ([{"fieldName":"...","fieldValue":"..."}]). Unknown keys are rejected. The preview looks up each company so wrong IDs fail before anything is sent. Preview → confirm.`),
			mcp.WithString("companies_json", mcp.Description("JSON array of company updates (max 10)."), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to apply.")),
		),
		Handler: ct.handleCompanyBulkUpdate,
	})

	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/companies/addresses/bulk_create",
		Tier:    middleware.TierR1,
		Summary: "Create up to 10 company addresses (across companies) in one call",
		Tool: mcp.NewTool("b2b_companies_addresses_bulk_create",
			mcp.WithDescription(`Create up to 10 B2B company addresses via POST /addresses/bulk; rows may belong to different companies. addresses_json is a JSON array; each object needs company_id, address_line1, city, country (full name) and country_code (ISO2; may be omitted only for the United States). Optional: address_line2, state (full name), state_code, zip_code, phone, label, first_name, last_name, is_billing, is_shipping, is_default_billing, is_default_shipping. Unknown keys are rejected. The preview checks that every company exists. Preview → confirm.`),
			mcp.WithString("addresses_json", mcp.Description("JSON array of addresses (max 10)."), mcp.Required()),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to create.")),
		),
		Handler: ct.handleAddressBulkCreate,
	})
}

// ---- bulk company update ----

type b2bCompanyBulkUpdateRow struct {
	CompanyID       int                         `json:"company_id"`
	CompanyName     *string                     `json:"company_name"`
	CompanyEmail    *string                     `json:"company_email"`
	CompanyPhone    *string                     `json:"company_phone"`
	CompanyAddress1 *string                     `json:"company_address1"`
	CompanyAddress2 *string                     `json:"company_address2"`
	CompanyCity     *string                     `json:"company_city"`
	CompanyState    *string                     `json:"company_state"`
	CompanyCountry  *string                     `json:"company_country"`
	CompanyZip      *string                     `json:"company_zip"`
	Description     *string                     `json:"description"`
	CustomerGroupID *int                        `json:"customer_group_id"`
	ExtraFields     []bigcommerce.B2BExtraField `json:"extra_fields"`
}

// b2bCompanyFieldLimits are the documented maximum lengths for company
// profile fields on the B2B Management API.
var b2bCompanyFieldLimits = []struct {
	key string
	max int
	get func(r *b2bCompanyBulkUpdateRow) *string
}{
	{"company_name", 200, func(r *b2bCompanyBulkUpdateRow) *string { return r.CompanyName }},
	{"company_email", 200, func(r *b2bCompanyBulkUpdateRow) *string { return r.CompanyEmail }},
	{"company_phone", 50, func(r *b2bCompanyBulkUpdateRow) *string { return r.CompanyPhone }},
	{"company_address1", 200, func(r *b2bCompanyBulkUpdateRow) *string { return r.CompanyAddress1 }},
	{"company_address2", 200, func(r *b2bCompanyBulkUpdateRow) *string { return r.CompanyAddress2 }},
	{"company_city", 100, func(r *b2bCompanyBulkUpdateRow) *string { return r.CompanyCity }},
	{"company_state", 50, func(r *b2bCompanyBulkUpdateRow) *string { return r.CompanyState }},
	{"company_country", 200, func(r *b2bCompanyBulkUpdateRow) *string { return r.CompanyCountry }},
	{"company_zip", 50, func(r *b2bCompanyBulkUpdateRow) *string { return r.CompanyZip }},
}

func parseCompanyBulkUpdate(raw string) ([]bigcommerce.B2BCompanyBulkUpdateItem, error) {
	var rows []b2bCompanyBulkUpdateRow
	if err := decodeStrictJSON(raw, &rows); err != nil {
		return nil, fmt.Errorf("invalid companies_json: %v", err)
	}
	if err := checkBatchLen(len(rows), "companies_json"); err != nil {
		return nil, err
	}
	seen := map[int]bool{}
	out := make([]bigcommerce.B2BCompanyBulkUpdateItem, len(rows))
	for i := range rows {
		r := &rows[i]
		if r.CompanyID <= 0 {
			return nil, fmt.Errorf("companies_json[%d]: company_id must be a positive integer", i)
		}
		if seen[r.CompanyID] {
			return nil, fmt.Errorf("companies_json[%d]: company %d appears more than once", i, r.CompanyID)
		}
		seen[r.CompanyID] = true

		item := bigcommerce.B2BCompanyBulkUpdateItem{CompanyID: r.CompanyID}
		hasField := false
		for _, lim := range b2bCompanyFieldLimits {
			v := lim.get(r)
			if v == nil {
				continue
			}
			s := strings.TrimSpace(*v)
			if s == "" {
				return nil, fmt.Errorf("companies_json[%d]: %s must not be empty (omit it to leave it unchanged)", i, lim.key)
			}
			if utf8.RuneCountInString(s) > lim.max {
				return nil, fmt.Errorf("companies_json[%d]: %s is longer than %d characters", i, lim.key, lim.max)
			}
			hasField = true
		}
		if r.CompanyEmail != nil && !strings.Contains(*r.CompanyEmail, "@") {
			return nil, fmt.Errorf("companies_json[%d]: company_email %q is not an email address", i, *r.CompanyEmail)
		}
		item.CompanyName = trimPtr(r.CompanyName)
		item.CompanyEmail = trimPtr(r.CompanyEmail)
		item.CompanyPhone = trimPtr(r.CompanyPhone)
		item.AddressLine1 = trimPtr(r.CompanyAddress1)
		item.AddressLine2 = trimPtr(r.CompanyAddress2)
		item.City = trimPtr(r.CompanyCity)
		item.State = trimPtr(r.CompanyState)
		item.Country = trimPtr(r.CompanyCountry)
		item.ZipCode = trimPtr(r.CompanyZip)
		if r.Description != nil {
			item.Description = strings.TrimSpace(*r.Description)
			hasField = hasField || item.Description != ""
		}
		if r.CustomerGroupID != nil {
			if *r.CustomerGroupID < 0 {
				return nil, fmt.Errorf("companies_json[%d]: customer_group_id must be >= 0", i)
			}
			item.CustomerGroupID = r.CustomerGroupID
			hasField = true
		}
		for j, ef := range r.ExtraFields {
			if strings.TrimSpace(ef.FieldName) == "" {
				return nil, fmt.Errorf("companies_json[%d].extra_fields[%d]: fieldName is required", i, j)
			}
		}
		if len(r.ExtraFields) > 0 {
			item.ExtraFields = r.ExtraFields
			hasField = true
		}
		if !hasField {
			return nil, fmt.Errorf("companies_json[%d]: company %d has no fields to update", i, r.CompanyID)
		}
		out[i] = item
	}
	return out, nil
}

func (ct *CompanyTools) handleCompanyBulkUpdate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	raw, _ := args["companies_json"].(string)
	if strings.TrimSpace(raw) == "" {
		return shared.ToolError("companies_json is required (a JSON array of company updates)"), nil
	}
	items, err := parseCompanyBulkUpdate(raw)
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		changes := make([]map[string]any, 0, len(items))
		var missing []string
		for _, it := range items {
			co, gerr := ct.bc.GetB2BCompany(ctx, it.CompanyID)
			if gerr != nil || co == nil {
				missing = append(missing, fmt.Sprintf("%d (%v)", it.CompanyID, gerr))
				continue
			}
			changes = append(changes, map[string]any{
				"company_id":   it.CompanyID,
				"current_name": co.CompanyName,
				"patch":        it.B2BCompanyUpdate,
			})
		}
		if len(missing) > 0 {
			return shared.ToolError("could not load companies: %s. Remove or fix them before updating.", strings.Join(missing, "; ")), nil
		}
		return shared.ToolJSON(map[string]any{
			"status":  "preview",
			"action":  "bulk_update_b2b_companies",
			"count":   len(items),
			"changes": changes,
			"message": fmt.Sprintf("Will update %d B2B company account(s) in one call. Fields not listed stay unchanged. Pass confirmed=true.", len(items)),
		})
	}

	for _, it := range items {
		ct.cache.ForContext(ctx).Delete(fmt.Sprintf("b2b_company:%d", it.CompanyID))
	}
	result, err := ct.bc.BulkUpdateB2BCompanies(ctx, items)
	if err != nil {
		return shared.ToolError("failed to bulk update B2B companies: %v", err), nil
	}
	ids := make([]int, len(items))
	for i, it := range items {
		ids[i] = it.CompanyID
	}
	return shared.ToolJSON(map[string]any{
		"status":      "updated",
		"count":       len(items),
		"company_ids": ids,
		"response":    result,
		"next_step":   "Use b2b/companies/get to confirm a company's new values.",
	})
}

// ---- bulk address create ----

type b2bAddressBulkRow struct {
	CompanyID         int    `json:"company_id"`
	AddressLine1      string `json:"address_line1"`
	AddressLine2      string `json:"address_line2"`
	City              string `json:"city"`
	State             string `json:"state"`
	StateCode         string `json:"state_code"`
	Country           string `json:"country"`
	CountryCode       string `json:"country_code"`
	ZipCode           string `json:"zip_code"`
	Phone             string `json:"phone"`
	Label             string `json:"label"`
	FirstName         string `json:"first_name"`
	LastName          string `json:"last_name"`
	IsBilling         bool   `json:"is_billing"`
	IsShipping        bool   `json:"is_shipping"`
	IsDefaultBilling  bool   `json:"is_default_billing"`
	IsDefaultShipping bool   `json:"is_default_shipping"`
}

func parseAddressBulkCreate(raw string) ([]bigcommerce.B2BAddressCreate, []string, error) {
	var rows []b2bAddressBulkRow
	if err := decodeStrictJSON(raw, &rows); err != nil {
		return nil, nil, fmt.Errorf("invalid addresses_json: %v", err)
	}
	if err := checkBatchLen(len(rows), "addresses_json"); err != nil {
		return nil, nil, err
	}
	var warnings []string
	defaultBilling := map[int]int{}
	defaultShipping := map[int]int{}
	out := make([]bigcommerce.B2BAddressCreate, len(rows))
	for i, r := range rows {
		if r.CompanyID <= 0 {
			return nil, nil, fmt.Errorf("addresses_json[%d]: company_id must be a positive integer", i)
		}
		line1, city, country := strings.TrimSpace(r.AddressLine1), strings.TrimSpace(r.City), strings.TrimSpace(r.Country)
		if line1 == "" || city == "" || country == "" {
			return nil, nil, fmt.Errorf("addresses_json[%d]: address_line1, city and country are required", i)
		}
		code := strings.ToUpper(strings.TrimSpace(r.CountryCode))
		if code == "" {
			if !isUnitedStates(country) {
				return nil, nil, fmt.Errorf("addresses_json[%d]: country_code (ISO2) is required for %q", i, country)
			}
			code = "US"
		}
		if len(code) != 2 {
			return nil, nil, fmt.Errorf("addresses_json[%d]: country_code must be a two-letter ISO code, got %q", i, r.CountryCode)
		}
		if r.IsDefaultBilling && !r.IsBilling {
			warnings = append(warnings, fmt.Sprintf("addresses_json[%d]: is_default_billing is set but is_billing is false", i))
		}
		if r.IsDefaultShipping && !r.IsShipping {
			warnings = append(warnings, fmt.Sprintf("addresses_json[%d]: is_default_shipping is set but is_shipping is false", i))
		}
		if r.IsDefaultBilling {
			defaultBilling[r.CompanyID]++
		}
		if r.IsDefaultShipping {
			defaultShipping[r.CompanyID]++
		}
		out[i] = bigcommerce.B2BAddressCreate{
			CompanyID:         r.CompanyID,
			FirstName:         strings.TrimSpace(r.FirstName),
			LastName:          strings.TrimSpace(r.LastName),
			AddressLine1:      line1,
			AddressLine2:      strings.TrimSpace(r.AddressLine2),
			City:              city,
			State:             strings.TrimSpace(r.State),
			StateCode:         strings.TrimSpace(r.StateCode),
			Country:           country,
			CountryCode:       code,
			ZipCode:           strings.TrimSpace(r.ZipCode),
			PhoneNumber:       strings.TrimSpace(r.Phone),
			Label:             strings.TrimSpace(r.Label),
			IsBilling:         r.IsBilling,
			IsShipping:        r.IsShipping,
			IsDefaultBilling:  r.IsDefaultBilling,
			IsDefaultShipping: r.IsDefaultShipping,
		}
	}
	for _, m := range []struct {
		label  string
		counts map[int]int
	}{{"default billing", defaultBilling}, {"default shipping", defaultShipping}} {
		for _, cid := range sortedKeys(m.counts) {
			if m.counts[cid] > 1 {
				warnings = append(warnings, fmt.Sprintf("company %d has %d rows marked %s; only one can win", cid, m.counts[cid], m.label))
			}
		}
	}
	return out, warnings, nil
}

func (ct *CompanyTools) handleAddressBulkCreate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	raw, _ := args["addresses_json"].(string)
	if strings.TrimSpace(raw) == "" {
		return shared.ToolError("addresses_json is required (a JSON array of addresses)"), nil
	}
	items, warnings, err := parseAddressBulkCreate(raw)
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	if !middleware.IsConfirmedFromArgs(args) {
		perCompany := map[int]int{}
		for _, it := range items {
			perCompany[it.CompanyID]++
		}
		companies := make([]map[string]any, 0, len(perCompany))
		var missing []string
		for _, cid := range sortedKeys(perCompany) {
			co, gerr := ct.bc.GetB2BCompany(ctx, cid)
			if gerr != nil || co == nil {
				missing = append(missing, fmt.Sprintf("%d (%v)", cid, gerr))
				continue
			}
			companies = append(companies, map[string]any{
				"company_id":   cid,
				"company_name": co.CompanyName,
				"new_rows":     perCompany[cid],
			})
		}
		if len(missing) > 0 {
			return shared.ToolError("could not load companies: %s. Fix the company_id values before creating.", strings.Join(missing, "; ")), nil
		}
		out := map[string]any{
			"status":    "preview",
			"action":    "bulk_create_b2b_addresses",
			"count":     len(items),
			"companies": companies,
			"payload":   items,
			"message":   fmt.Sprintf("Will create %d address(es) in one call. Pass confirmed=true.", len(items)),
		}
		if len(warnings) > 0 {
			out["warnings"] = warnings
		}
		return shared.ToolJSON(out)
	}

	result, err := ct.bc.BulkCreateB2BAddresses(ctx, items)
	if err != nil {
		return shared.ToolError("failed to bulk create B2B addresses: %v", err), nil
	}
	return shared.ToolJSON(map[string]any{
		"status":    "created",
		"count":     len(items),
		"response":  result,
		"next_step": "Use b2b/companies/addresses/list with company_id to see the new address IDs.",
	})
}

// ---- helpers ----

// decodeStrictJSON decodes raw into dest, rejecting unknown keys and
// trailing data so misspelled fields fail instead of being dropped.
func decodeStrictJSON(raw string, dest any) error {
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return err
	}
	if dec.More() {
		return fmt.Errorf("unexpected data after the JSON array")
	}
	return nil
}

func checkBatchLen(n int, key string) error {
	if n == 0 {
		return fmt.Errorf("%s must contain at least one row", key)
	}
	if n > bigcommerce.MaxB2BBatchSize {
		return fmt.Errorf("%s: at most %d rows per call, got %d", key, bigcommerce.MaxB2BBatchSize, n)
	}
	return nil
}

func trimPtr(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func isUnitedStates(country string) bool {
	switch strings.ToLower(strings.TrimSpace(country)) {
	case "us", "usa", "united states", "united states of america":
		return true
	}
	return false
}

func sortedKeys(m map[int]int) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}
