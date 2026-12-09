//go:build ignore

// WRITE probe: do nested layers (a layer that has its own layers) resolve?
// Creates throwaway mcp-test-nest-* price lists, a throwaway customer group and one
// assignment (so the Pricing API has a primary to resolve), then deletes
// exactly what it created.
//
//	set -a && . ./.env && set +a
//	go run scripts/probe_pricelists_nested.go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/config"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/tools/catalog"
)

const channelID = 1741970

var (
	ctx      = context.Background()
	c        *bigcommerce.Client
	lists    []int
	groupID  int
	assigned int
)

func errStr(err error) string {
	var ae *bigcommerce.APIError
	if errors.As(err, &ae) {
		return fmt.Sprintf("HTTP %d %s", ae.StatusCode, string(ae.Body))
	}
	return err.Error()
}

func must(label string, err error) {
	if err != nil {
		fmt.Printf("FATAL %s: %s\n", label, errStr(err))
		panic(label)
	}
}

func mk(name string) int {
	pl, err := c.CreatePriceList(ctx, bigcommerce.PriceListCreate{Name: name})
	must("create "+name, err)
	lists = append(lists, pl.ID)
	return pl.ID
}

func setLayers(id int, layerIDs ...int) error {
	ls := make([]bigcommerce.PriceListLayer, 0, len(layerIDs))
	for _, l := range layerIDs {
		ls = append(ls, bigcommerce.PriceListLayer{PriceListID: l})
	}
	_, err := c.UpdatePriceList(ctx, id, bigcommerce.PriceListUpdate{Layers: &ls})
	return err
}

func price(listID, variantID int, v float64) {
	must("record", c.UpsertPriceListRecords(ctx, listID, []bigcommerce.PriceListRecordUpsert{{VariantID: variantID, Currency: "usd", Price: &v}}))
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	c = bigcommerce.NewClient(cfg.BigCommerce, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	defer c.Close()

	defer func() {
		recover()
		fmt.Println("\n=== CLEANUP ===")
		if assigned != 0 {
			fmt.Println("delete assignments for list", assigned, "->", c.DeletePriceListAssignments(ctx, bigcommerce.PriceListAssignmentDeleteParams{PriceListID: assigned}))
		}
		for i := len(lists) - 1; i >= 0; i-- {
			fmt.Println("delete list", lists[i], "->", c.DeletePriceList(ctx, lists[i]))
		}
		if groupID != 0 {
			fmt.Println("delete group", groupID, "->", c.DeleteCustomerGroup(ctx, groupID))
		}
	}()

	// 4 variants that exist in the demo store.
	rows, err := c.ListPriceListRecords(ctx, 13, bigcommerce.PriceListRecordListParams{Limit: 4, Page: 1})
	must("sample variants", err)
	if len(rows) < 4 {
		panic("need 4 variants")
	}
	v1, v2, v3, v4 := rows[0].VariantID, rows[1].VariantID, rows[2].VariantID, rows[3].VariantID

	P, A, B, C, D := mk("mcp-test-nest-p"), mk("mcp-test-nest-a"), mk("mcp-test-nest-b"), mk("mcp-test-nest-c"), mk("mcp-test-nest-d")
	// P -> [A, B]; A -> [C]; C -> [D]
	must("C layers", setLayers(C, D))
	must("A layers", setLayers(A, C))
	must("P layers", setLayers(P, A, B))
	price(C, v1, 11.11) // only in C            (depth 2 under A)
	price(D, v2, 22.22) // only in D            (depth 3: P>A>C>D)
	price(A, v3, 33.33) // control: direct layer
	price(B, v4, 44.44) // v4 in B (direct, 2nd layer) ...
	price(C, v4, 55.55) // ... and in C (nested under A, 1st layer): DFS would give 55.55

	g, err := c.CreateCustomerGroup(ctx, bigcommerce.CustomerGroupCreate{Name: "mcp-test-nest-group"})
	must("group", err)
	groupID = g.ID
	must("assign", c.CreatePriceListAssignments(ctx, []bigcommerce.PriceListAssignmentCreate{{PriceListID: P, CustomerGroupID: groupID, ChannelID: channelID}}))
	assigned = P

	fmt.Printf("P=%d A=%d B=%d C=%d D=%d  group=%d\nvariants v1=%d(only C) v2=%d(only D) v3=%d(A control) v4=%d(B=44.44, C=55.55)\n", P, A, B, C, D, groupID, v1, v2, v3, v4)

	items := []bigcommerce.PricingItem{}
	prods := map[int]int{}
	for _, r := range rows {
		prods[r.VariantID] = r.ProductID
	}
	for _, v := range []int{v1, v2, v3, v4} {
		items = append(items, bigcommerce.PricingItem{ProductID: prods[v], VariantID: v})
	}
	out, err := c.GetPricingProducts(ctx, bigcommerce.PricingProductsRequest{ChannelID: channelID, CustomerGroupID: groupID, CurrencyCode: "USD", Items: items})
	must("pricing", err)
	fmt.Println("\n=== Pricing API (group assigned to P, channel", channelID, ") ===")
	for _, o := range out {
		fmt.Printf("variant %d -> calculated %.2f\n", o.VariantID, o.CalculatedPrice.AsEntered)
	}
	fmt.Println("expectations: v3=33.33 (control). v1: 11.11 if nested resolves else catalog. v2: 22.22 if depth-3 resolves. v4: 55.55 = depth-first, 44.44 = direct-first / breadth-first.")

	// What does our resolve tool say?
	reg := discovery.NewRegistry()
	reg.RegisterCategory("catalog", "Catalog")
	reg.RegisterCategory("catalog/pricelists", "Price lists")
	catalog.NewPriceLists(c).RegisterTools(reg)
	res, _ := reg.GetTool("catalog/pricelists/resolve").Handler(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "r", Arguments: map[string]any{
		"variant_ids": []any{float64(v1), float64(v2), float64(v3), float64(v4)}, "currency_code": "USD",
		"channel_id": float64(channelID), "customer_group_id": float64(groupID)}}})
	var rr map[string]any
	_ = json.Unmarshal([]byte(res.Content[0].(mcp.TextContent).Text), &rr)
	fmt.Println("\n=== current resolve tool ===")
	for _, v := range rr["variants"].([]any) {
		m := v.(map[string]any)
		src := m["source"].(map[string]any)
		fmt.Printf("variant %v price=%v source=%v list=%v attribution=%v\n", m["variant_id"], m["price"].(map[string]any)["as_entered"], src["type"], src["price_list_id"], m["attribution"])
	}

	// Cycle: X -> Y, then Y -> X.
	X, Y := mk("mcp-test-nest-x"), mk("mcp-test-nest-y")
	must("X->Y", setLayers(X, Y))
	fmt.Println("\n=== cycle: Y -> X while X -> Y ===")
	fmt.Println("result:", func() string {
		if err := setLayers(Y, X); err != nil {
			return "REJECTED " + errStr(err)
		}
		return "ACCEPTED"
	}())
	// 3-node cycle too
	Z := mk("mcp-test-nest-z")
	must("reset Y", setLayers(Y, Z))
	fmt.Println("3-cycle (Z -> X while X->Y->Z):", func() string {
		if err := setLayers(Z, X); err != nil {
			return "REJECTED " + errStr(err)
		}
		return "ACCEPTED"
	}())
}
