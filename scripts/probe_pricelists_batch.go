//go:build ignore

// WRITE probe: cross-list PUT /v3/pricelists/records. Checks the success body,
// the shape of a partial failure, the per-request size limit, rows without a
// price, and duplicate rows. Uses two throwaway mcp-test-batch-* lists and
// deletes them (and their records) at the end.
//
//	set -a && . ./.env && set +a
//	go run scripts/probe_pricelists_batch.go
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/config"
)

var ctx = context.Background()

type item struct {
	PriceListID int      `json:"price_list_id"`
	VariantID   int      `json:"variant_id,omitempty"`
	SKU         string   `json:"sku,omitempty"`
	Currency    string   `json:"currency"`
	Price       *float64 `json:"price,omitempty"`
	SalePrice   *float64 `json:"sale_price,omitempty"`
}

func f(v float64) *float64 { return &v }

func show(body []byte, err error) string {
	if err != nil {
		var ae *bigcommerce.APIError
		if errors.As(err, &ae) {
			b := string(ae.Body)
			if len(b) > 900 {
				b = b[:900] + "..."
			}
			return fmt.Sprintf("HTTP %d %s", ae.StatusCode, b)
		}
		return err.Error()
	}
	b := string(body)
	if len(b) > 300 {
		b = b[:300] + "..."
	}
	return "200 " + b
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	c := bigcommerce.NewClient(cfg.BigCommerce, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	defer c.Close()

	var lists []int
	for _, name := range []string{"mcp-test-batch-a", "mcp-test-batch-b"} {
		pl, err := c.CreatePriceList(ctx, bigcommerce.PriceListCreate{Name: name})
		if err != nil {
			fmt.Println("create list:", err)
			return
		}
		lists = append(lists, pl.ID)
	}
	defer func() {
		for _, id := range lists {
			fmt.Println("CLEANUP delete list", id, "->", c.DeletePriceList(ctx, id))
		}
	}()
	A, B := lists[0], lists[1]
	fmt.Println("lists:", A, B)

	vs, err := c.SearchVariants(ctx, map[string]string{})
	if err != nil {
		fmt.Println("variants:", err)
		return
	}
	var withSKU []bigcommerce.Variant
	for _, v := range vs {
		if v.SKU != "" {
			withSKU = append(withSKU, v)
		}
	}
	fmt.Printf("variants: %d (%d with sku)\n", len(vs), len(withSKU))
	v0, v1, v2 := withSKU[0], withSKU[1], withSKU[2]

	put := func(items []item) string { body, err := c.Put(ctx, "pricelists/records", items); return show(body, err) }
	dump := func(label string) {
		for _, id := range lists {
			got, err := c.ListPriceListRecords(ctx, id, bigcommerce.PriceListRecordListParams{VariantIDs: []int{v0.ID, v1.ID, v2.ID}})
			if err != nil {
				fmt.Println("  list", id, err)
				continue
			}
			for _, g := range got {
				sp := "nil"
				if g.SalePrice != nil {
					sp = fmt.Sprint(*g.SalePrice)
				}
				fmt.Printf("  %s list %d variant %d %s price %v sale %s\n", label, id, g.VariantID, g.Currency, *g.Price, sp)
			}
		}
	}

	fmt.Println("\n1. cross-list, variant_id and sku:", put([]item{
		{PriceListID: A, VariantID: v0.ID, Currency: "usd", Price: f(10)},
		{PriceListID: B, VariantID: v0.ID, Currency: "usd", Price: f(20)},
		{PriceListID: A, SKU: v1.SKU, Currency: "usd", Price: f(11)},
	}))
	dump("after 1:")

	fmt.Println("\n2. partial: valid A, negative B, unknown list, unknown variant, valid B:", put([]item{
		{PriceListID: A, VariantID: v2.ID, Currency: "usd", Price: f(12)},
		{PriceListID: B, VariantID: v1.ID, Currency: "usd", Price: f(-1)},
		{PriceListID: 99999999, VariantID: v0.ID, Currency: "usd", Price: f(5)},
		{PriceListID: A, VariantID: 99999999, Currency: "usd", Price: f(5)},
		{PriceListID: B, VariantID: v2.ID, Currency: "usd", Price: f(22)},
	}))
	dump("after 2:")

	fmt.Println("\n3. new record without price:", put([]item{{PriceListID: B, SKU: v1.SKU, Currency: "usd", SalePrice: f(3)}}))
	fmt.Println("3b. existing record, sale_price only:", put([]item{{PriceListID: A, VariantID: v0.ID, Currency: "usd", SalePrice: f(9)}}))
	dump("after 3:")

	fmt.Println("\n4. same row twice:", put([]item{
		{PriceListID: A, VariantID: v1.ID, Currency: "usd", Price: f(1)},
		{PriceListID: A, VariantID: v1.ID, Currency: "usd", Price: f(2)},
	}))
	fmt.Println("4b. both variant_id and sku:", put([]item{{PriceListID: A, VariantID: v1.ID, SKU: v1.SKU, Currency: "usd", Price: f(1)}}))
	fmt.Println("4c. missing currency:", put([]item{{PriceListID: A, VariantID: v1.ID, Price: f(1)}}))

	rows := func(n int) []item {
		var out []item
		for _, id := range lists {
			for _, v := range vs {
				if len(out) == n {
					return out
				}
				out = append(out, item{PriceListID: id, VariantID: v.ID, Currency: "usd", Price: f(9.99)})
			}
		}
		return out
	}
	for _, n := range []int{1000, 1001, 1500} {
		r := rows(n)
		if len(r) < n {
			fmt.Printf("\nN=%d: SKIPPED (only %d rows)\n", n, len(r))
			continue
		}
		start := time.Now()
		fmt.Printf("\nN=%d: %s (%.1fs)\n", n, put(r), time.Since(start).Seconds())
	}
}
