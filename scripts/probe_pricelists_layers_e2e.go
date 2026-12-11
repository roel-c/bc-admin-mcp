//go:build ignore

// End-to-end check of the layers MCP tool handlers against the live store.
// Creates throwaway mcp-test-e2e-* lists through the real handlers, round-trips
// layers (create, reorder, clear, omit, delete preview), then deletes exactly
// the lists it created.
//
//	set -a && . ./.env && set +a
//	go run scripts/probe_pricelists_layers_e2e.go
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

var (
	ctx     = context.Background()
	reg     = discovery.NewRegistry()
	created []int
	failed  bool
)

func call(path string, args map[string]any) map[string]any {
	req := mcp.CallToolRequest{Params: mcp.CallToolParams{Name: path, Arguments: args}}
	res, err := reg.GetTool(path).Handler(ctx, req)
	if err != nil {
		fmt.Printf("  %s -> Go error: %v\n", path, err)
		failed = true
		return nil
	}
	text := res.Content[0].(mcp.TextContent).Text
	if res.IsError {
		return map[string]any{"_error": text}
	}
	var out map[string]any
	_ = json.Unmarshal([]byte(text), &out)
	return out
}

func check(label string, ok bool, detail any) {
	status := "PASS"
	if !ok {
		status = "FAIL"
		failed = true
	}
	fmt.Printf("[%s] %s  %v\n", status, label, detail)
}

func layersOfGet(id int) []any {
	out := call("catalog/pricelists/get", map[string]any{"price_list_id": float64(id)})
	pl, _ := out["price_list"].(map[string]any)
	l, _ := pl["layers"].([]any)
	ids := make([]any, 0, len(l))
	for _, x := range l {
		ids = append(ids, x.(map[string]any)["price_list_id"])
	}
	return ids
}

func mk(name string, extra map[string]any) int {
	args := map[string]any{"name": name, "confirmed": true}
	for k, v := range extra {
		args[k] = v
	}
	out := call("catalog/pricelists/create", args)
	pl, _ := out["price_list"].(map[string]any)
	id, _ := pl["id"].(float64)
	if id == 0 {
		fmt.Printf("create %s failed: %v\n", name, out)
		failed = true
		return 0
	}
	created = append(created, int(id))
	return int(id)
}

func lr(ids ...int) []any {
	out := make([]any, 0, len(ids))
	for _, id := range ids {
		out = append(out, map[string]any{"price_list_id": float64(id)})
	}
	return out
}

func ids(xs ...int) []any {
	out := make([]any, 0, len(xs))
	for _, x := range xs {
		out = append(out, float64(x))
	}
	return out
}

func equal(a, b []any) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	c := bigcommerce.NewClient(cfg.BigCommerce, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	defer c.Close()
	reg.RegisterCategory("catalog", "Catalog")
	reg.RegisterCategory("catalog/pricelists", "Price lists")
	catalog.NewPriceLists(c).RegisterTools(reg)

	defer func() {
		fmt.Println("\n=== CLEANUP ===")
		for i := len(created) - 1; i >= 0; i-- {
			if _, err := c.Delete(ctx, fmt.Sprintf("pricelists/%d", created[i])); err != nil {
				fmt.Printf("delete %d failed: %v\n", created[i], err)
				failed = true
			} else {
				fmt.Printf("deleted %d\n", created[i])
			}
		}
		if failed {
			os.Exit(1)
		}
	}()

	a := mk("mcp-test-e2e-a", nil)
	b := mk("mcp-test-e2e-b", nil)
	cc := mk("mcp-test-e2e-c", nil)
	if a == 0 || b == 0 || cc == 0 {
		return
	}

	// Preview must not write.
	prev := call("catalog/pricelists/create", map[string]any{"name": "mcp-test-e2e-primary", "layers": lr(b, cc)})
	check("create preview includes layers", prev["status"] == "pending_confirmation" && prev["layer_details"] != nil, prev["would_create"])
	check("preview created nothing", len(created) == 3, created)

	p := mk("mcp-test-e2e-primary", map[string]any{"layers": lr(b, cc)})
	if p == 0 {
		return
	}
	check("create round-trips layers [B,C]", equal(layersOfGet(p), ids(b, cc)), layersOfGet(p))

	list := call("catalog/pricelists/list", map[string]any{"ids": ids(p)})
	rows, _ := list["price_lists"].([]any)
	var listLayers []any
	if len(rows) == 1 {
		for _, x := range rows[0].(map[string]any)["layers"].([]any) {
			listLayers = append(listLayers, x.(map[string]any)["price_list_id"])
		}
	}
	check("list returns layers (and id:in filter works)", equal(listLayers, ids(b, cc)), listLayers)

	prev = call("catalog/pricelists/update", map[string]any{"price_list_id": float64(p), "layers": lr(cc, b)})
	ch, _ := prev["layers_change"].(map[string]any)
	check("update preview shows reorder diff", ch != nil && ch["reordered"] == true, ch)
	check("preview did not change layers", equal(layersOfGet(p), ids(b, cc)), layersOfGet(p))

	call("catalog/pricelists/update", map[string]any{"price_list_id": float64(p), "layers": lr(cc, b), "confirmed": true})
	check("update layers-only [C,B]", equal(layersOfGet(p), ids(cc, b)), layersOfGet(p))

	call("catalog/pricelists/update", map[string]any{"price_list_id": float64(p), "name": "mcp-test-e2e-primary-renamed", "confirmed": true})
	check("rename with layers omitted keeps layers", equal(layersOfGet(p), ids(cc, b)), layersOfGet(p))

	// Delete preview should flag P as a user of B.
	del := call("catalog/pricelists/delete", map[string]any{"price_list_id": float64(b)})
	usedBy, _ := del["used_as_layer_by"].([]any)
	check("delete preview flags primary using B as layer", len(usedBy) == 1 && usedBy[0].(map[string]any)["id"] == float64(p), del["warning"])

	// 6 layers rejected client-side, API never called.
	six := call("catalog/pricelists/update", map[string]any{"price_list_id": float64(p), "layers": lr(1, 2, 3, 4, 5, 6)})
	check("6 layers rejected with readable error", six["_error"] != nil, six["_error"])

	// Nonexistent layer id caught in preview.
	missing := call("catalog/pricelists/update", map[string]any{"price_list_id": float64(p), "layers": lr(999999)})
	check("nonexistent layer id rejected in preview", missing["_error"] != nil, missing["_error"])

	call("catalog/pricelists/update", map[string]any{"price_list_id": float64(p), "layers": []any{}, "confirmed": true})
	check("update [] clears all layers", equal(layersOfGet(p), ids()), layersOfGet(p))
}
