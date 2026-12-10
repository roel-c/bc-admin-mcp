package b2b

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/middleware"
	"github.com/roel-c/bc-admin-mcp/internal/tools/shared"
)

// maxQuoteEmailCC caps the CC list. B2B Edition documents no limit; this
// keeps a single call from mailing a long list by mistake.
const maxQuoteEmailCC = 10

func (ct *CompanyTools) registerQuoteEmailTools(reg *discovery.Registry) {
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "b2b/quotes/send_email",
		Tier:    middleware.TierR3,
		Summary: "Email a quote to its buyer using a built-in quote email template",
		Tool: mcp.NewTool("b2b_quotes_send_email",
			mcp.WithDescription("Email a B2B quote to the buyer on the quote (contactInfo.email), formatted with one of B2B Edition's quote email templates, optionally with the quote PDF attached and extra CC recipients. This sends real email: the preview shows the quote, recipient and CC list. email may be omitted; when given it must match the buyer email on the quote. Preview → confirm."),
			mcp.WithNumber("quote_id", mcp.Description("Quote ID"), mcp.Required()),
			mcp.WithString("template", mcp.Description("Email template name, exactly as listed."), mcp.Required(), mcp.Enum(bigcommerce.B2BQuoteEmailTemplates...)),
			mcp.WithString("email", mcp.Description("Recipient; must match the quote's buyer email. Defaults to it.")),
			mcp.WithBoolean("attach_pdf", mcp.Description("Attach the quote PDF (default false).")),
			mcp.WithArray("cc", mcp.Description("Extra recipients to CC (max 10)."), mcp.Items(map[string]any{"type": "string"})),
			mcp.WithString("language", mcp.Description("Language of the email and PDF."), mcp.Enum(bigcommerce.B2BQuoteEmailLanguages...)),
			mcp.WithBoolean("confirmed", mcp.Description("Pass true to send.")),
		),
		Handler: ct.handleQuoteSendEmail,
	})
}

func (ct *CompanyTools) handleQuoteSendEmail(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()
	id, err := shared.ReadPositiveInt(args, "quote_id")
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}
	template, _ := args["template"].(string)
	if !slices.Contains(bigcommerce.B2BQuoteEmailTemplates, template) {
		return shared.ToolError("template must be one of: %s", strings.Join(bigcommerce.B2BQuoteEmailTemplates, ", ")), nil
	}
	lang, _ := args["language"].(string)
	if lang != "" && !slices.Contains(bigcommerce.B2BQuoteEmailLanguages, lang) {
		return shared.ToolError("language must be one of: %s", strings.Join(bigcommerce.B2BQuoteEmailLanguages, ", ")), nil
	}
	cc, err := readEmailList(args, "cc", maxQuoteEmailCC)
	if err != nil {
		return shared.ToolError("%s", err.Error()), nil
	}

	quote, err := ct.bc.GetB2BQuote(ctx, id)
	if err != nil {
		return shared.ToolError("failed to get B2B quote %d: %v", id, err), nil
	}
	buyer := anyToString(asStringMap(quote["contactInfo"])["email"])
	if buyer == "" {
		return shared.ToolError("quote %d has no buyer email (contactInfo.email); set one with b2b/quotes/update first", id), nil
	}
	recipient := buyer
	if v, ok := args["email"].(string); ok && strings.TrimSpace(v) != "" {
		if !strings.EqualFold(strings.TrimSpace(v), buyer) {
			return shared.ToolError("email %q does not match the buyer email on quote %d (%s). B2B Edition only sends to the buyer; add other people with cc.", v, id, buyer), nil
		}
	}
	for _, c := range cc {
		if strings.EqualFold(c, buyer) {
			return shared.ToolError("cc includes the buyer (%s), who already receives the email", buyer), nil
		}
	}

	req := bigcommerce.B2BQuoteEmail{
		QuoteID:       strconv.Itoa(id),
		Email:         recipient,
		WithAttach:    shared.ReadBool(args, "attach_pdf"),
		EmailTemplate: template,
		CCTo:          cc,
		EmailLang:     lang,
	}

	if !middleware.IsConfirmedFromArgs(args) {
		preview := map[string]any{
			"status":       "preview",
			"action":       "send_b2b_quote_email",
			"quote_id":     id,
			"quote_number": anyToString(quote["quoteNumber"]),
			"quote_title":  anyToString(quote["quoteTitle"]),
			"to":           recipient,
			"cc":           cc,
			"template":     template,
			"attach_pdf":   req.WithAttach,
			"message":      fmt.Sprintf("Will email quote %d to %s%s. This cannot be recalled. Pass confirmed=true.", id, recipient, ccSuffix(cc)),
		}
		if lang != "" {
			preview["language"] = lang
		}
		return shared.ToolJSON(preview)
	}

	if err := ct.bc.SendB2BQuoteEmail(ctx, req); err != nil {
		return shared.ToolError("failed to send email for B2B quote %d: %v", id, err), nil
	}
	return shared.ToolJSON(map[string]any{"status": "sent", "quote_id": id, "to": recipient, "cc": cc, "template": template})
}

// readEmailList reads an optional array of email addresses, trimming and
// de-duplicating them (case-insensitively) and enforcing max.
func readEmailList(args map[string]any, key string, max int) ([]string, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil, nil
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an array of email addresses", key)
	}
	seen := map[string]bool{}
	var out []string
	for i, v := range arr {
		s, ok := v.(string)
		s = strings.TrimSpace(s)
		if !ok || s == "" || !strings.Contains(s, "@") || strings.ContainsAny(s, " ,;") {
			return nil, fmt.Errorf("%s[%d] must be a single email address", key, i)
		}
		if seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
	}
	if len(out) > max {
		return nil, fmt.Errorf("%s: at most %d addresses", key, max)
	}
	return out, nil
}

func ccSuffix(cc []string) string {
	if len(cc) == 0 {
		return ""
	}
	return fmt.Sprintf(" (cc %s)", strings.Join(cc, ", "))
}
