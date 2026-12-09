//go:build ignore

// Read-only raw probes for price list layers (cascading price lists).
// Prints raw JSON so fields the typed structs drop (e.g. `layers`) are visible.
// POST /v3/pricing/products is a calculation endpoint and does not mutate.
//
//	set -a && . ./.env && set +a
//	go run scripts/probe_pricelists.go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/config"
)

const (
	primaryListID   = 15
	fallbackListID  = 13
	channelID       = 1741970
	customerGroupID = 38
)

func show(label string, body []byte, err error) {
	fmt.Printf("\n=== %s ===\n", label)
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return
	}
	var v any
	if json.Unmarshal(body, &v) != nil {
		fmt.Println(string(body))
		return
	}
	out, _ := json.MarshalIndent(v, "", "  ")
	s := string(out)
	if len(s) > 3500 {
		s = s[:3500] + "\n... (truncated)"
	}
	fmt.Println(s)
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	c := bigcommerce.NewClient(cfg.BigCommerce, logger)
	defer c.Close()
	ctx := context.Background()

	body, err := c.Get(ctx, fmt.Sprintf("pricelists/%d", primaryListID))
	show("GET pricelists/15 (primary; expect layers?)", body, err)

	body, err = c.Get(ctx, "pricelists?limit=5")
	show("GET pricelists?limit=5 (do list rows carry layers?)", body, err)

	body, err = c.Get(ctx, fmt.Sprintf("pricelists/%d", fallbackListID))
	show("GET pricelists/13 (a fallback list; any layer back-reference?)", body, err)

	body, err = c.Get(ctx, fmt.Sprintf("pricelists/assignments?price_list_id:in=%d,%d", primaryListID, fallbackListID))
	show("GET assignments for 15 and 13", body, err)

	body, err = c.Get(ctx, "pricelists/records?limit=3")
	show("GET pricelists/records?limit=3 (cross-list read)", body, err)

	body, err = c.Get(ctx, fmt.Sprintf("pricelists/%d/records?limit=2&include=bulk_pricing_tiers,sku", fallbackListID))
	show("GET pricelists/13/records?include=bulk_pricing_tiers,sku", body, err)

	// Pricing API: pick one variant that has a record in list 13.
	var env struct {
		Data []struct {
			ProductID int    `json:"product_id"`
			VariantID int    `json:"variant_id"`
			Currency  string `json:"currency"`
		} `json:"data"`
	}
	raw, err := c.Get(ctx, fmt.Sprintf("pricelists/%d/records?limit=1", fallbackListID))
	if err == nil && json.Unmarshal(raw, &env) == nil && len(env.Data) > 0 {
		r := env.Data[0]
		payload := map[string]any{
			"channel_id":        channelID,
			"customer_group_id": customerGroupID,
			"currency_code":     strings.ToUpper(r.Currency),
			"items":             []map[string]any{{"product_id": r.ProductID, "variant_id": r.VariantID}},
		}
		body, err = c.Post(ctx, "pricing/products", payload)
		show(fmt.Sprintf("POST pricing/products (product %d variant %d)", r.ProductID, r.VariantID), body, err)
	} else {
		fmt.Println("\n(skipping pricing probe: no record found in list 13)", err)
	}
}
