package catalog

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/middleware"
)

const priceMatchTolerance = 0.005

func (p *PriceLists) registerResolveTool(reg *discovery.Registry) {
	reg.RegisterTool(&discovery.ToolDef{
		Path:    "catalog/pricelists/resolve",
		Tier:    middleware.TierR0,
		Summary: "Show the price shoppers resolve for variants in a channel/group/currency, and which price list or layer supplied it",
		Description: "Read-only. Calls the Pricing API (POST /v3/pricing/products) for the authoritative price, then walks the " +
			"matching assignments, primary price list and its layers to attribute the price to a source, because the Pricing API " +
			"does not say which list supplied it. Resolves at quantity 1 (bulk tiers are not applied).",
		Tool: mcp.NewTool("catalog_pricelists_resolve",
			mcp.WithDescription("Resolve the shopper price for up to 25 variants and attribute it to the primary list, a fallback layer, or the catalog."),
			mcp.WithArray("variant_ids", mcp.Description("Variant IDs to price (1-25)."), mcp.WithNumberItems(), mcp.Required()),
			mcp.WithString("currency_code", mcp.Description("Transactional currency code, e.g. USD."), mcp.Required()),
			mcp.WithNumber("channel_id", mcp.Description("Sales channel the shopper is on. Omit for the API default channel.")),
			mcp.WithNumber("customer_group_id", mcp.Description("Shopper's customer group. Omit for a guest / ungrouped shopper.")),
		),
		Handler: p.handleResolvePrices,
	})
}

type resolveCandidate struct {
	assignments []bigcommerce.PriceListAssignment
	rank        int
	primary     bigcommerce.PriceList
	chain       []bigcommerce.PriceList // active lists only, primary first
}

type resolveSource struct {
	kind     string // primary | layer | catalog
	list     *bigcommerce.PriceList
	position int // 0 for primary, 1-based for layers
	price    float64
}

func (s resolveSource) json() map[string]any {
	out := map[string]any{"type": s.kind}
	if s.list != nil {
		out["price_list_id"] = s.list.ID
		out["price_list_name"] = s.list.Name
	}
	if s.kind == "layer" {
		out["layer_position"] = s.position
	}
	return out
}

func assignmentRank(a bigcommerce.PriceListAssignment) (int, string) {
	switch {
	case a.CustomerGroupID != 0 && a.ChannelID != 0:
		return 0, "customer group + channel"
	case a.CustomerGroupID != 0:
		return 1, "customer group (all channels)"
	case a.ChannelID != 0:
		return 2, "channel (all groups)"
	default:
		return 3, "unscoped"
	}
}

func assignmentMatches(a bigcommerce.PriceListAssignment, channelID, groupID int) bool {
	return (a.ChannelID == 0 || a.ChannelID == channelID) &&
		(a.CustomerGroupID == 0 || a.CustomerGroupID == groupID)
}

func recordPrice(r bigcommerce.PriceListRecord) (float64, bool) {
	switch {
	case r.CalculatedPrice != nil:
		return *r.CalculatedPrice, true
	case r.SalePrice != nil:
		return *r.SalePrice, true
	case r.Price != nil:
		return *r.Price, true
	}
	return 0, false
}

func pricesMatch(a, b float64) bool { return math.Abs(a-b) < priceMatchTolerance }

func pricingJSON(pp *bigcommerce.PricingPrice) any {
	if pp == nil {
		return nil
	}
	return map[string]any{
		"as_entered":    pp.AsEntered,
		"tax_exclusive": pp.TaxExclusive,
		"tax_inclusive": pp.TaxInclusive,
	}
}

func (p *PriceLists) handleResolvePrices(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := request.GetArguments()

	variantIDs, err := readOptionalPositiveIntArray(args, "variant_ids")
	if err != nil {
		return toolError("%s", err.Error()), nil
	}
	variantIDs = dedupeInts(variantIDs)
	if len(variantIDs) == 0 {
		return toolError("variant_ids is required (1-%d variant IDs)", bigcommerce.MaxPricingItems), nil
	}
	if len(variantIDs) > bigcommerce.MaxPricingItems {
		return toolError("variant_ids: maximum %d per call, got %d", bigcommerce.MaxPricingItems, len(variantIDs)), nil
	}
	currency, _, err := readOptionalTrimmedString(args, "currency_code")
	if err != nil {
		return toolError("%s", err.Error()), nil
	}
	if currency == "" {
		return toolError("currency_code is required (e.g. USD)"), nil
	}
	currency = strings.ToUpper(currency)
	channelID, _, err := readOptionalPositiveInt(args, "channel_id")
	if err != nil {
		return toolError("%s", err.Error()), nil
	}
	groupID, _, err := readOptionalPositiveInt(args, "customer_group_id")
	if err != nil {
		return toolError("%s", err.Error()), nil
	}

	// 1. variant -> product / sku
	idStrs := make([]string, 0, len(variantIDs))
	for _, id := range variantIDs {
		idStrs = append(idStrs, strconv.Itoa(id))
	}
	variants, err := p.bc.SearchVariants(ctx, map[string]string{"id:in": strings.Join(idStrs, ",")})
	if err != nil {
		return toolError("look up variants: %v", err), nil
	}
	variantByID := make(map[int]bigcommerce.Variant, len(variants))
	for _, v := range variants {
		variantByID[v.ID] = v
	}
	var missing []int
	items := make([]bigcommerce.PricingItem, 0, len(variantIDs))
	for _, id := range variantIDs {
		v, ok := variantByID[id]
		if !ok {
			missing = append(missing, id)
			continue
		}
		items = append(items, bigcommerce.PricingItem{ProductID: v.ProductID, VariantID: id})
	}
	if len(missing) > 0 {
		return toolError("variant(s) not found: %v", missing), nil
	}

	// 2. authoritative price
	priced, err := p.bc.GetPricingProducts(ctx, bigcommerce.PricingProductsRequest{
		ChannelID:       channelID,
		CustomerGroupID: groupID,
		CurrencyCode:    currency,
		Items:           items,
	})
	if err != nil {
		return toolError("pricing lookup: %v", err), nil
	}
	pricedByVariant := make(map[int]bigcommerce.PricingProduct, len(priced))
	for _, pr := range priced {
		pricedByVariant[pr.VariantID] = pr
	}

	// 3. candidate primaries from assignments, most specific first
	assignments, err := p.bc.ListPriceListAssignments(ctx, bigcommerce.PriceListAssignmentListParams{})
	if err != nil {
		return toolError("list price list assignments: %v", err), nil
	}
	allLists, err := p.bc.ListPriceLists(ctx, bigcommerce.PriceListListParams{})
	if err != nil {
		return toolError("list price lists: %v", err), nil
	}
	listByID := make(map[int]bigcommerce.PriceList, len(allLists))
	for _, l := range allLists {
		listByID[l.ID] = l
	}

	warnings := []string{}
	candidates := buildResolveCandidates(assignments, listByID, channelID, groupID, &warnings)

	// 4. records for every active list in any chain, fetched once per list
	recordsByList := map[int]map[int]bigcommerce.PriceListRecord{}
	for _, c := range candidates {
		for _, l := range c.chain {
			if _, done := recordsByList[l.ID]; done {
				continue
			}
			rows, err := p.bc.ListPriceListRecords(ctx, l.ID, bigcommerce.PriceListRecordListParams{
				VariantIDs: variantIDs,
				Currency:   strings.ToLower(currency),
			})
			if err != nil {
				return toolError("list records for price list %d: %v", l.ID, err), nil
			}
			byVariant := make(map[int]bigcommerce.PriceListRecord, len(rows))
			for _, r := range rows {
				byVariant[r.VariantID] = r
			}
			recordsByList[l.ID] = byVariant
		}
	}

	// 5. attribute each variant
	rows := make([]map[string]any, 0, len(variantIDs))
	for _, id := range variantIDs {
		v := variantByID[id]
		pr, ok := pricedByVariant[id]
		row := map[string]any{"variant_id": id, "product_id": v.ProductID, "sku": v.SKU}
		if !ok || pr.CalculatedPrice == nil {
			row["error"] = "Pricing API returned no price for this variant"
			rows = append(rows, row)
			continue
		}
		actual := pr.CalculatedPrice.AsEntered
		row["price"] = pricingJSON(pr.CalculatedPrice)
		if pr.SalePrice != nil {
			row["sale_price"] = pricingJSON(pr.SalePrice)
		}
		if pr.RetailPrice != nil {
			row["retail_price"] = pricingJSON(pr.RetailPrice)
		}
		if pr.MinimumAdvertisedPrice != nil {
			row["minimum_advertised_price"] = pricingJSON(pr.MinimumAdvertisedPrice)
		}

		sims := make([]resolveSource, 0, len(candidates))
		for _, c := range candidates {
			sims = append(sims, simulateChain(c, id, recordsByList))
		}
		source, attribution, note := attribute(sims, actual)
		row["source"] = source.json()
		row["attribution"] = attribution
		if note != "" {
			row["note"] = note
		}
		if len(candidates) > 1 || attribution == "mismatch" {
			simOut := make([]map[string]any, 0, len(sims))
			for i, s := range sims {
				e := s.json()
				e["primary_price_list_id"] = candidates[i].primary.ID
				if s.kind != "catalog" {
					e["record_price"] = s.price
				}
				simOut = append(simOut, e)
			}
			row["simulated"] = simOut
		}
		rows = append(rows, row)
	}

	// 6. context output
	candOut := make([]map[string]any, 0, len(candidates))
	for _, c := range candidates {
		chain := make([]map[string]any, 0, len(c.chain))
		for i, l := range c.chain {
			e := map[string]any{"price_list_id": l.ID, "name": l.Name}
			if i == 0 {
				e["role"] = "primary"
			} else {
				e["role"] = "layer"
				e["layer_position"] = i
			}
			chain = append(chain, e)
		}
		asg := make([]map[string]any, 0, len(c.assignments))
		for _, a := range c.assignments {
			_, label := assignmentRank(a)
			asg = append(asg, map[string]any{"assignment_id": a.ID, "targets": label})
		}
		candOut = append(candOut, map[string]any{
			"primary_price_list_id": c.primary.ID,
			"name":                  c.primary.Name,
			"active":                c.primary.Active,
			"assignments":           asg,
			"evaluated_chain":       chain,
		})
	}
	if len(candidates) > 1 {
		warnings = append(warnings,
			"more than one assignment matches this context and BigCommerce does not document their precedence; each variant is attributed to the candidate whose price matches the Pricing API")
	}
	if len(candidates) == 0 {
		warnings = append(warnings,
			"no price list assignment matches this channel/customer group, so the price comes from the catalog (or a customer group discount rule)")
	}

	ctxOut := map[string]any{"currency_code": currency, "channel_id": channelID, "customer_group_id": groupID}
	return toolJSON(map[string]any{
		"context":    ctxOut,
		"quantity":   1,
		"candidates": candOut,
		"variants":   rows,
		"warnings":   warnings,
		"notes": []string{
			"Prices are the Pricing API's calculated_price as entered; resolved at quantity 1 (bulk pricing tiers are not applied).",
			"Attribution: 'confirmed' = the attributed list's record price equals the Pricing API price; 'inferred' = no price list record found, so the price is attributed to the catalog; 'mismatch' = the walk disagrees with the Pricing API.",
		},
	})
}

// buildResolveCandidates returns the distinct primary lists whose assignments
// match the shopper context, most specific assignment first, each with its
// evaluated chain (the primary then its active layers). An inactive primary
// has an empty chain: BigCommerce evaluates none of its layers.
func buildResolveCandidates(assignments []bigcommerce.PriceListAssignment, listByID map[int]bigcommerce.PriceList, channelID, groupID int, warnings *[]string) []resolveCandidate {
	var matched []bigcommerce.PriceListAssignment
	for _, a := range assignments {
		if assignmentMatches(a, channelID, groupID) {
			matched = append(matched, a)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool {
		ri, _ := assignmentRank(matched[i])
		rj, _ := assignmentRank(matched[j])
		if ri != rj {
			return ri < rj
		}
		return matched[i].ID < matched[j].ID
	})

	var out []resolveCandidate
	index := map[int]int{}
	for _, a := range matched {
		if i, ok := index[a.PriceListID]; ok {
			out[i].assignments = append(out[i].assignments, a)
			continue
		}
		primary, ok := listByID[a.PriceListID]
		if !ok {
			*warnings = append(*warnings, fmt.Sprintf("assignment %d references price list %d, which was not found", a.ID, a.PriceListID))
			continue
		}
		rank, _ := assignmentRank(a)
		c := resolveCandidate{assignments: []bigcommerce.PriceListAssignment{a}, rank: rank, primary: primary}
		if primary.Active {
			c.chain = append(c.chain, primary)
			for _, l := range primary.Layers {
				layer, ok := listByID[l.PriceListID]
				if !ok {
					*warnings = append(*warnings, fmt.Sprintf("price list %d lists layer %d, which was not found", primary.ID, l.PriceListID))
					continue
				}
				if layer.Active {
					c.chain = append(c.chain, layer)
					if len(layer.Layers) > 0 {
						*warnings = append(*warnings, fmt.Sprintf(
							"layer %d (%q) has its own layers, which BigCommerce ignores (nested layers are not evaluated); only price list %d's direct layers were walked", layer.ID, layer.Name, primary.ID))
					}
				}
			}
		} else {
			*warnings = append(*warnings, fmt.Sprintf("price list %d (%q) is inactive, so it and its layers are not evaluated", primary.ID, primary.Name))
		}
		index[a.PriceListID] = len(out)
		out = append(out, c)
	}
	return out
}

// simulateChain returns the first record found walking the chain, else catalog.
func simulateChain(c resolveCandidate, variantID int, recordsByList map[int]map[int]bigcommerce.PriceListRecord) resolveSource {
	for i, l := range c.chain {
		rec, ok := recordsByList[l.ID][variantID]
		if !ok {
			continue
		}
		price, ok := recordPrice(rec)
		if !ok {
			continue
		}
		l := l
		kind := "layer"
		if i == 0 {
			kind = "primary"
		}
		return resolveSource{kind: kind, list: &l, position: i, price: price}
	}
	return resolveSource{kind: "catalog"}
}

// attribute picks the source consistent with the Pricing API's price.
func attribute(sims []resolveSource, actual float64) (resolveSource, string, string) {
	for _, s := range sims {
		if s.kind != "catalog" && pricesMatch(s.price, actual) {
			return s, "confirmed", ""
		}
	}
	for _, s := range sims {
		if s.kind == "catalog" {
			return s, "inferred", "no price list record found for this variant/currency in the evaluated chain; price taken from the catalog (or a customer group discount rule)"
		}
	}
	if len(sims) == 0 {
		return resolveSource{kind: "catalog"}, "inferred", "no price list assignment matches this context"
	}
	s := sims[0]
	return s, "mismatch", fmt.Sprintf(
		"walking the chain gives %.2f but the Pricing API returned %.2f; possible causes: a customer group discount rule, a sale price or bulk tier, or an assignment precedence this tool does not model",
		s.price, actual)
}

func dedupeInts(in []int) []int {
	seen := make(map[int]bool, len(in))
	out := make([]int, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
