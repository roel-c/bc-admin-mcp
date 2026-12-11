//go:build ignore

// WRITE probe: real per-request limit of PUT /v3/pricelists/{id}/records and
// the shape of a partial failure. Uses one throwaway mcp-test-upsert-probe list and
// deletes it (and its records) at the end.
//
//	set -a && . ./.env && set +a
//	go run scripts/probe_pricelists_upsert_limit.go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/config"
)

var ctx = context.Background()

func show(err error) string {
	if err == nil {
		return "OK"
	}
	var ae *bigcommerce.APIError
	if errors.As(err, &ae) {
		b := string(ae.Body)
		if len(b) > 700 {
			b = b[:700] + "..."
		}
		return fmt.Sprintf("HTTP %d %s", ae.StatusCode, b)
	}
	return err.Error()
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	c := bigcommerce.NewClient(cfg.BigCommerce, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	defer c.Close()

	pl, err := c.CreatePriceList(ctx, bigcommerce.PriceListCreate{Name: "mcp-test-upsert-probe"})
	if err != nil {
		fmt.Println("create list:", show(err))
		return
	}
	defer func() {
		fmt.Println("\n=== CLEANUP === delete list", pl.ID, "->", c.DeletePriceList(ctx, pl.ID))
	}()

	vs, err := c.SearchVariants(ctx, map[string]string{})
	if err != nil {
		fmt.Println("variants:", err)
		return
	}
	fmt.Printf("variants available: %d\n", len(vs))

	curBody, err := c.GetV2(ctx, "currencies")
	var curs []struct {
		Code    string `json:"currency_code"`
		Enabled bool   `json:"enabled"`
	}
	_ = json.Unmarshal(curBody, &curs)
	var codes []string
	for _, cu := range curs {
		if cu.Enabled {
			codes = append(codes, strings.ToLower(cu.Code))
		}
	}
	fmt.Println("enabled currencies:", codes, "err:", err)

	rows := func(n int) []bigcommerce.PriceListRecordUpsert {
		var out []bigcommerce.PriceListRecordUpsert
		for _, code := range codes {
			for _, v := range vs {
				if len(out) == n {
					return out
				}
				p := 9.99
				out = append(out, bigcommerce.PriceListRecordUpsert{VariantID: v.ID, Currency: code, Price: &p})
			}
		}
		return out
	}

	for _, n := range []int{101, 250, 898, 1000, 1001} {
		r := rows(n)
		if len(r) < n {
			fmt.Printf("N=%d: SKIPPED (only %d distinct variant/currency rows available)\n", n, len(r))
			continue
		}
		start := time.Now()
		err := c.UpsertPriceListRecords(ctx, pl.ID, r)
		fmt.Printf("N=%d: %s (%.1fs)\n", n, show(err), time.Since(start).Seconds())
	}

	// Partial failure: valid, nonexistent variant, valid.
	p := 1.11
	bad := []bigcommerce.PriceListRecordUpsert{
		{VariantID: vs[0].ID, Currency: "usd", Price: &p},
		{VariantID: 99999999, Currency: "usd", Price: &p},
		{VariantID: vs[1].ID, Currency: "usd", Price: &p},
	}
	fmt.Println("\npartial failure (valid, nonexistent variant, valid):", show(c.UpsertPriceListRecords(ctx, pl.ID, bad)))
	got, _ := c.ListPriceListRecords(ctx, pl.ID, bigcommerce.PriceListRecordListParams{VariantIDs: []int{vs[0].ID, vs[1].ID}, Currency: "usd"})
	for _, g := range got {
		fmt.Printf("  after: variant %d price %v\n", g.VariantID, *g.Price)
	}

	// Same variant+currency twice in one payload.
	q := 2.22
	dup := []bigcommerce.PriceListRecordUpsert{
		{VariantID: vs[2].ID, Currency: "usd", Price: &p},
		{VariantID: vs[2].ID, Currency: "usd", Price: &q},
	}
	fmt.Println("\nduplicate variant+currency in one payload:", show(c.UpsertPriceListRecords(ctx, pl.ID, dup)))
}
