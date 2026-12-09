//go:build ignore

// WRITE probes for price list layers. Creates throwaway lists named
// mcp-test-probe-*, exercises layers behaviour, then deletes exactly the IDs it
// created (deferred, so cleanup runs even if a probe fails).
//
//	set -a && . ./.env && set +a
//	go run scripts/probe_pricelists_write.go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/config"
)

var (
	ctx     = context.Background()
	c       *bigcommerce.Client
	created []int
)

func fail(err error) string {
	var ae *bigcommerce.APIError
	if errors.As(err, &ae) {
		return fmt.Sprintf("HTTP %d body=%s", ae.StatusCode, string(ae.Body))
	}
	return err.Error()
}

func compact(b []byte) string {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return string(b)
	}
	o, _ := json.Marshal(v)
	return string(o)
}

func layersOf(id int) string {
	b, err := c.Get(ctx, fmt.Sprintf("pricelists/%d", id))
	if err != nil {
		return "GET failed: " + fail(err)
	}
	var env struct {
		Data map[string]any `json:"data"`
	}
	_ = json.Unmarshal(b, &env)
	o, _ := json.Marshal(map[string]any{
		"layers": env.Data["layers"], "name": env.Data["name"], "active": env.Data["active"],
		"prices_entered_with_tax": env.Data["prices_entered_with_tax"],
	})
	return string(o)
}

func create(label string, body map[string]any) int {
	b, err := c.Post(ctx, "pricelists", body)
	if err != nil {
		fmt.Printf("CREATE %s -> ERROR %s\n", label, fail(err))
		return 0
	}
	var env struct {
		Data struct {
			ID int `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(b, &env)
	created = append(created, env.Data.ID)
	fmt.Printf("CREATE %s -> id=%d resp=%s\n", label, env.Data.ID, compact(b))
	return env.Data.ID
}

func layers(ids ...int) []map[string]int {
	out := make([]map[string]int, 0, len(ids))
	for _, id := range ids {
		out = append(out, map[string]int{"price_list_id": id})
	}
	return out
}

func put(label string, id int, body map[string]any) {
	b, err := c.Put(ctx, fmt.Sprintf("pricelists/%d", id), body)
	if err != nil {
		fmt.Printf("PUT %s -> ERROR %s\n", label, fail(err))
	} else {
		fmt.Printf("PUT %s -> OK resp=%s\n", label, compact(b))
	}
	fmt.Printf("     readback: %s\n", layersOf(id))
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	c = bigcommerce.NewClient(cfg.BigCommerce, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	defer c.Close()

	defer func() {
		fmt.Println("\n=== CLEANUP ===")
		for i := len(created) - 1; i >= 0; i-- {
			id := created[i]
			if _, err := c.Delete(ctx, fmt.Sprintf("pricelists/%d", id)); err != nil {
				fmt.Printf("delete %d -> %s\n", id, fail(err))
			} else {
				fmt.Printf("deleted %d\n", id)
			}
		}
	}()

	fmt.Println("=== 1. create lists ===")
	var L [7]int
	for i := range L {
		L[i] = create(fmt.Sprintf("mcp-test-probe-l%d", i+1), map[string]any{"name": fmt.Sprintf("mcp-test-probe-l%d", i+1), "active": true})
		if L[i] == 0 {
			return
		}
	}
	inactive := create("inactive", map[string]any{"name": "mcp-test-probe-inactive", "active": false})

	fmt.Println("\n=== 2. layers on create round-trips? ===")
	P := create("primary with layers [L1,L2]", map[string]any{"name": "mcp-test-probe-primary", "active": true, "layers": layers(L[0], L[1])})
	if P == 0 {
		return
	}
	fmt.Printf("     readback: %s\n", layersOf(P))

	fmt.Println("\n=== 3. three-state update ===")
	put("reorder [L2,L1]", P, map[string]any{"layers": layers(L[1], L[0])})
	put("omit layers, rename only", P, map[string]any{"name": "mcp-test-probe-primary-renamed"})
	put("clear []", P, map[string]any{"layers": []any{}})
	put("null layers", P, map[string]any{"layers": nil})

	fmt.Println("\n=== 4. limits ===")
	put("5 layers", P, map[string]any{"layers": layers(L[0], L[1], L[2], L[3], L[4])})
	put("6 layers", P, map[string]any{"layers": layers(L[0], L[1], L[2], L[3], L[4], L[5])})

	fmt.Println("\n=== 5. validation ===")
	put("self as layer", P, map[string]any{"layers": layers(P)})
	put("duplicate layer", P, map[string]any{"layers": layers(L[0], L[0])})
	put("nonexistent layer id", P, map[string]any{"layers": layers(999999)})
	put("inactive layer", P, map[string]any{"layers": layers(inactive)})
	put("primary has layers + deactivate primary", P, map[string]any{"active": false})
	put("reactivate primary", P, map[string]any{"active": true})
	put("chain: L1 gets layer L2 while P layers include L1", L[0], map[string]any{"layers": layers(L[1])})

	fmt.Println("\n=== 6. tax flag ===")
	put("set layers [L1] for tax test", P, map[string]any{"layers": layers(L[0])})
	T := create("prices_entered_with_tax=true", map[string]any{"name": "mcp-test-probe-taxinc", "active": true, "prices_entered_with_tax": true})
	if T != 0 {
		fmt.Printf("     readback: %s\n", layersOf(T))
		put("layer tax-inclusive list T under exclusive P", P, map[string]any{"layers": layers(T)})
		put("change prices_entered_with_tax on layered P", P, map[string]any{"prices_entered_with_tax": true})
	}

	fmt.Println("\n=== 7. delete a list that is used as a layer ===")
	put("P layers [L1,L2]", P, map[string]any{"layers": layers(L[0], L[1])})
	if _, err := c.Delete(ctx, fmt.Sprintf("pricelists/%d", L[0])); err != nil {
		fmt.Printf("DELETE L1 (layer of P) -> ERROR %s\n", fail(err))
	} else {
		fmt.Printf("DELETE L1 (layer of P) -> OK\n")
		created = removeID(created, L[0])
	}
	fmt.Printf("     P readback after delete: %s\n", layersOf(P))
}

func removeID(s []int, id int) []int {
	out := s[:0]
	for _, v := range s {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}
