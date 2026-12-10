//go:build ignore

// Read-only live check of catalog/pricelists/resolve against the demo store:
// primary list 15 (group 38, channel 1741970) with fallback layers 13,12,11,14.
//
//	set -a && . ./.env && set +a
//	go run scripts/probe_pricelists_resolve.go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/config"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/tools/catalog"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	c := bigcommerce.NewClient(cfg.BigCommerce, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	defer c.Close()
	ctx := context.Background()
	reg := discovery.NewRegistry()
	reg.RegisterCategory("catalog", "Catalog")
	reg.RegisterCategory("catalog/pricelists", "Price lists")
	catalog.NewPriceLists(c).RegisterTools(reg)

	seen := map[int]bool{}
	var ids []any
	for _, lid := range []int{15, 13, 12, 11, 14} {
		rows, err := c.ListPriceListRecords(ctx, lid, bigcommerce.PriceListRecordListParams{Limit: 6, Page: 1})
		if err != nil {
			fmt.Println("records", lid, err)
			continue
		}
		for _, r := range rows {
			if !seen[r.VariantID] && len(ids) < 25 {
				seen[r.VariantID] = true
				ids = append(ids, float64(r.VariantID))
			}
		}
	}
	fmt.Printf("variants: %d\n", len(ids))

	run := func(label string, args map[string]any) {
		args["variant_ids"] = ids
		args["currency_code"] = "USD"
		res, _ := reg.GetTool("catalog/pricelists/resolve").Handler(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "resolve", Arguments: args}})
		text := res.Content[0].(mcp.TextContent).Text
		if res.IsError {
			fmt.Printf("\n=== %s ===\nERROR %s\n", label, text)
			return
		}
		var out map[string]any
		_ = json.Unmarshal([]byte(text), &out)
		fmt.Printf("\n=== %s ===\n", label)
		for _, w := range out["warnings"].([]any) {
			fmt.Println("WARN:", w)
		}
		for _, v := range out["variants"].([]any) {
			m := v.(map[string]any)
			src := m["source"].(map[string]any)
			price := m["price"].(map[string]any)["as_entered"]
			fmt.Printf("%-22v %8v  %-8v %-9v list=%v layer=%v\n", m["sku"], price, src["type"], m["attribution"], src["price_list_id"], src["layer_position"])
		}
	}
	run("group 38 on channel 1741970", map[string]any{"channel_id": float64(1741970), "customer_group_id": float64(38)})
	run("group 17, no channel match needed", map[string]any{"channel_id": float64(1741970), "customer_group_id": float64(17)})
	run("guest on channel 1741970", map[string]any{"channel_id": float64(1741970)})
}
