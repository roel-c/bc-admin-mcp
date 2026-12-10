package promotions

import (
	"testing"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// draft wraps an action (and optional condition) in a minimal valid draft.
func draft(action map[string]any, cond map[string]any) map[string]any {
	r := map[string]any{"action": action}
	if cond != nil {
		r["condition"] = cond
	}
	return map[string]any{
		"redemption_type": "AUTOMATIC",
		"rules":           []any{r},
	}
}

func ids(xs ...float64) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func comboCond() map[string]any {
	return map[string]any{"combo": map[string]any{"items": []any{
		map[string]any{"quantity": float64(1), "products": ids(130)},
		map[string]any{"quantity": float64(1), "brands": ids(35)},
	}}}
}

func assertErr(t *testing.T, err error, wantErr string) {
	t.Helper()
	if wantErr == "" {
		require.NoError(t, err)
		return
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), wantErr)
}

func TestValidateAction(t *testing.T) {
	disc := map[string]any{"percentage_amount": "10"}
	tests := []struct {
		name    string
		action  map[string]any
		cond    map[string]any
		wantErr string // substring; empty means valid
	}{
		// fixed_price_set: the original bug was that the tools demanded `price`.
		{
			name:   "fixed_price_set with fixed_price and quantity",
			action: map[string]any{"fixed_price_set": map[string]any{"fixed_price": "49.99", "quantity": float64(2), "items": map[string]any{"products": ids(130)}}},
		},
		{
			name: "fixed_price_set with all optional fields",
			action: map[string]any{"fixed_price_set": map[string]any{
				"fixed_price": "10", "quantity": float64(1), "strategy": "MOST_EXPENSIVE_ONLY",
				"exclude_items_on_sale": true, "include_items_considered_by_condition": false,
			}},
		},
		{
			name:    "fixed_price_set rejects legacy price key",
			action:  map[string]any{"fixed_price_set": map[string]any{"price": "49.99", "quantity": float64(1)}},
			wantErr: "use fixed_price",
		},
		{
			name:    "fixed_price_set requires fixed_price",
			action:  map[string]any{"fixed_price_set": map[string]any{"quantity": float64(1)}},
			wantErr: "fixed_price_set.fixed_price is required",
		},
		{
			name:    "fixed_price_set requires quantity",
			action:  map[string]any{"fixed_price_set": map[string]any{"fixed_price": "5"}},
			wantErr: "fixed_price_set.quantity is required",
		},
		{
			name:    "fixed_price_set rejects zero quantity",
			action:  map[string]any{"fixed_price_set": map[string]any{"fixed_price": "5", "quantity": float64(0)}},
			wantErr: "quantity is required and must be an integer >= 1",
		},
		{
			name:    "fixed_price_set rejects numeric money",
			action:  map[string]any{"fixed_price_set": map[string]any{"fixed_price": float64(5), "quantity": float64(1)}},
			wantErr: "string-encoded amount",
		},
		{
			name:    "fixed_price_set rejects negative money",
			action:  map[string]any{"fixed_price_set": map[string]any{"fixed_price": "-5", "quantity": float64(1)}},
			wantErr: "string-encoded amount",
		},
		{
			name:    "fixed_price_set rejects unknown strategy",
			action:  map[string]any{"fixed_price_set": map[string]any{"fixed_price": "5", "quantity": float64(1), "strategy": "CHEAPEST"}},
			wantErr: "fixed_price_set.strategy must be one of",
		},

		// cart_items strategies
		{
			name:   "cart_items accepts LEAST_EXPENSIVE_ONLY",
			action: map[string]any{"cart_items": map[string]any{"discount": disc, "strategy": "LEAST_EXPENSIVE_ONLY"}},
		},
		{
			name:   "cart_items accepts MOST_EXPENSIVE_ONLY",
			action: map[string]any{"cart_items": map[string]any{"discount": disc, "strategy": "MOST_EXPENSIVE_ONLY"}},
		},
		{
			name:    "cart_items rejects unknown strategy",
			action:  map[string]any{"cart_items": map[string]any{"discount": disc, "strategy": "RANDOM"}},
			wantErr: "cart_items.strategy must be one of",
		},

		// shipping
		{
			name:   "shipping with wildcard zones",
			action: map[string]any{"shipping": map[string]any{"zone_ids": "*"}},
		},
		{
			name:   "shipping with zone id list",
			action: map[string]any{"shipping": map[string]any{"zone_ids": ids(1, 2)}},
		},
		{
			name:   "shipping tolerates read-only free_shipping alongside zone_ids",
			action: map[string]any{"shipping": map[string]any{"zone_ids": "*", "free_shipping": true}},
		},
		{
			name:    "shipping requires zone_ids",
			action:  map[string]any{"shipping": map[string]any{"free_shipping": true}},
			wantErr: "shipping.zone_ids is required",
		},
		{
			name:    "shipping rejects non-wildcard string zones",
			action:  map[string]any{"shipping": map[string]any{"zone_ids": "all"}},
			wantErr: `must be "*" or an array`,
		},
		{
			name:    "shipping rejects empty zone list",
			action:  map[string]any{"shipping": map[string]any{"zone_ids": []any{}}},
			wantErr: "non-empty array",
		},
		{
			name:    "shipping rejects zero zone id",
			action:  map[string]any{"shipping": map[string]any{"zone_ids": ids(0)}},
			wantErr: "zone_ids[0] must be a positive integer",
		},

		// shipping_discount
		{
			name:   "shipping_discount percentage on all methods",
			action: map[string]any{"shipping_discount": map[string]any{"discount": map[string]any{"percentage_amount": "50"}, "method_ids": "*"}},
		},
		{
			name:   "shipping_discount fixed on method list",
			action: map[string]any{"shipping_discount": map[string]any{"discount": map[string]any{"fixed_amount": "5"}, "method_ids": ids(3)}},
		},
		{
			name:    "shipping_discount requires discount",
			action:  map[string]any{"shipping_discount": map[string]any{"method_ids": "*"}},
			wantErr: "shipping_discount.discount is required",
		},
		{
			name:    "shipping_discount requires method_ids",
			action:  map[string]any{"shipping_discount": map[string]any{"discount": map[string]any{"percentage_amount": "50"}}},
			wantErr: "shipping_discount.method_ids is required",
		},
		{
			name: "shipping_discount rejects both discount kinds",
			action: map[string]any{"shipping_discount": map[string]any{
				"discount": map[string]any{"percentage_amount": "50", "fixed_amount": "5"}, "method_ids": "*",
			}},
			wantErr: "not both",
		},

		// combo
		{
			name:   "combo action with combo condition",
			action: map[string]any{"combo": map[string]any{"fixed_price": "20.00"}},
			cond:   comboCond(),
		},
		{
			name:   "combo condition nested under and",
			action: map[string]any{"combo": map[string]any{"fixed_price": "20.00"}},
			cond:   map[string]any{"and": []any{comboCond(), map[string]any{"cart": map[string]any{"minimum_quantity": float64(1)}}}},
		},
		{
			name:    "combo action without a condition",
			action:  map[string]any{"combo": map[string]any{"fixed_price": "20.00"}},
			wantErr: "must be paired with a combo condition",
		},
		{
			name:    "combo action with non-combo condition",
			action:  map[string]any{"combo": map[string]any{"fixed_price": "20.00"}},
			cond:    map[string]any{"cart": map[string]any{"minimum_quantity": float64(1)}},
			wantErr: "must be paired with a combo condition",
		},
		{
			name:    "combo requires fixed_price",
			action:  map[string]any{"combo": map[string]any{}},
			cond:    comboCond(),
			wantErr: "combo.fixed_price is required",
		},
		{
			name:    "combo fixed_price must be positive",
			action:  map[string]any{"combo": map[string]any{"fixed_price": "0"}},
			cond:    comboCond(),
			wantErr: "combo.fixed_price must be greater than 0",
		},

		// action selection
		{
			name:    "two actions rejected",
			action:  map[string]any{"combo": map[string]any{"fixed_price": "1"}, "shipping": map[string]any{"zone_ids": "*"}},
			wantErr: "exactly one of",
		},
		{
			name:    "no known action rejected",
			action:  map[string]any{"bogus": map[string]any{}},
			wantErr: "exactly one of",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertErr(t, validatePromotionDraft(draft(tt.action, tt.cond)), tt.wantErr)
		})
	}
}

func TestValidateItemMatcher(t *testing.T) {
	opt := func(typ, name string, values ...any) map[string]any {
		m := map[string]any{"values": values}
		if typ != "" {
			m["type"] = typ
		}
		if name != "" {
			m["name"] = name
		}
		return map[string]any{"product_option": m}
	}
	tests := []struct {
		name    string
		matcher map[string]any
		wantErr string
	}{
		{"products", map[string]any{"products": ids(1)}, ""},
		{"product_option", opt("string_match", "Color", "Red", "Blue"), ""},
		{"product_custom_field", map[string]any{"product_custom_field": map[string]any{"name": "ISBN-10", "values": []any{"0439538491"}}}, ""},
		{"product_option inside and/not", map[string]any{"and": []any{
			map[string]any{"products": ids(1)},
			map[string]any{"not": opt("string_match", "Size", "XS")},
		}}, ""},
		{"product_option wrong type", opt("regex", "Color", "Red"), `must be "string_match"`},
		{"product_option missing name", opt("string_match", "", "Red"), "product_option.name is required"},
		{"product_option empty values", opt("string_match", "Color"), "non-empty array of strings"},
		{"product_option not an object", map[string]any{"product_option": "Color"}, "must be an object"},
		{"product_custom_field missing name", map[string]any{"product_custom_field": map[string]any{"values": []any{"x"}}}, "product_custom_field.name is required"},
		{"product_custom_field non-string value", map[string]any{"product_custom_field": map[string]any{"name": "n", "values": []any{float64(1)}}}, "values[0] must be a string"},
		{"unknown key", map[string]any{"colors": ids(1)}, "unknown item matcher key"},
		{"empty", map[string]any{}, "at least one of"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertErr(t, validateItemMatcher(tt.matcher), tt.wantErr)
		})
	}
}

func TestValidateComboCondition(t *testing.T) {
	branch := func(q float64, key string, v ...float64) map[string]any {
		return map[string]any{"quantity": q, key: ids(v...)}
	}
	tests := []struct {
		name    string
		combo   map[string]any
		wantErr string
	}{
		{"two branches", map[string]any{"items": []any{branch(1, "products", 1), branch(2, "categories", 5)}}, ""},
		{"five branches with exclude_items_on_sale", map[string]any{
			"items":                 []any{branch(1, "products", 1), branch(1, "products", 2), branch(1, "brands", 3), branch(1, "variants", 4), branch(5, "categories", 5)},
			"exclude_items_on_sale": true,
		}, ""},
		{"one branch", map[string]any{"items": []any{branch(1, "products", 1)}}, "2 to 5 branches"},
		{"six branches", map[string]any{"items": []any{
			branch(1, "products", 1), branch(1, "products", 2), branch(1, "products", 3), branch(1, "products", 4), branch(1, "products", 5), branch(1, "products", 6),
		}}, "2 to 5 branches"},
		{"missing items", map[string]any{}, "2 to 5 branches"},
		{"quantity too high", map[string]any{"items": []any{branch(6, "products", 1), branch(1, "products", 2)}}, "quantity is required and must be an integer from 1 to 5"},
		{"quantity missing", map[string]any{"items": []any{map[string]any{"products": ids(1)}, branch(1, "products", 2)}}, "quantity is required"},
		{"branch with two matchers", map[string]any{"items": []any{
			map[string]any{"quantity": float64(1), "products": ids(1), "brands": ids(2)}, branch(1, "products", 2),
		}}, "exactly one of products/categories/brands/variants"},
		{"branch with no matcher", map[string]any{"items": []any{map[string]any{"quantity": float64(1)}, branch(1, "products", 2)}}, "exactly one of products/categories/brands/variants"},
		{"branch with unknown key", map[string]any{"items": []any{
			map[string]any{"quantity": float64(1), "products": ids(1), "colors": ids(2)}, branch(1, "products", 2),
		}}, "unknown key"},
		{"exclude_items_on_sale not bool", map[string]any{"items": []any{branch(1, "products", 1), branch(1, "products", 2)}, "exclude_items_on_sale": "yes"}, "must be a boolean"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertErr(t, validateCondition(map[string]any{"combo": tt.combo}), tt.wantErr)
		})
	}
}

// Conditions the validator already handled must keep working.
func TestValidateConditionExistingShapes(t *testing.T) {
	cart := map[string]any{"cart": map[string]any{"minimum_quantity": float64(2)}}
	require.NoError(t, validateCondition(map[string]any{"or": []any{cart, cart}}))
	require.NoError(t, validateCondition(map[string]any{"not": cart}))
	require.Error(t, validateCondition(map[string]any{"cart": cart["cart"], "or": []any{cart}}))
	require.Error(t, validateCondition(map[string]any{"unknown": cart}))
}

func TestValidateCodeGenRequest(t *testing.T) {
	tests := []struct {
		name    string
		req     bigcommerce.CodeGenRequest
		wantErr string
	}{
		{"minimal", bigcommerce.CodeGenRequest{BatchSize: 10}, ""},
		{"full", bigcommerce.CodeGenRequest{
			BatchSize: 250, Prefix: "SUM", Suffix: "END", Delimiter: "-", CodeLength: 8,
			ExcludeCharacters: []string{"O", "0", "I", "1"},
			Schedule:          &bigcommerce.CouponCodeSchedule{ValidFrom: "2026-07-01T04:00:00+00:00"},
		}, ""},
		{"zero batch", bigcommerce.CodeGenRequest{}, "batch_size must be at least 1"},
		{"batch over cap", bigcommerce.CodeGenRequest{BatchSize: 251}, "cannot exceed BigCommerce's per-call limit of 250"},
		{"code_length too short", bigcommerce.CodeGenRequest{BatchSize: 1, CodeLength: 5}, "code_length must be between 6 and 16"},
		{"code_length too long", bigcommerce.CodeGenRequest{BatchSize: 1, CodeLength: 17}, "code_length must be between 6 and 16"},
		{"lowercase prefix", bigcommerce.CodeGenRequest{BatchSize: 1, Prefix: "sum"}, "prefix may only contain capital letters"},
		{"suffix with space", bigcommerce.CodeGenRequest{BatchSize: 1, Suffix: "A B"}, "suffix may only contain capital letters"},
		{"prefix too long", bigcommerce.CodeGenRequest{BatchSize: 1, Prefix: "ABCDEFGHIJKLMNOPQRSTU"}, "prefix cannot exceed 20 characters"},
		{"bad delimiter", bigcommerce.CodeGenRequest{BatchSize: 1, Prefix: "A", Delimiter: "."}, "delimiter must be a single _ or -"},
		{"multi-char exclude", bigcommerce.CodeGenRequest{BatchSize: 1, ExcludeCharacters: []string{"AB"}}, "exclude_characters[0]"},
		{"lowercase exclude", bigcommerce.CodeGenRequest{BatchSize: 1, ExcludeCharacters: []string{"a"}}, "exclude_characters[0]"},
		{"too many excludes", bigcommerce.CodeGenRequest{BatchSize: 1, ExcludeCharacters: make([]string, 27)}, "more than 26"},
		{"schedule without valid_from", bigcommerce.CodeGenRequest{BatchSize: 1, Schedule: &bigcommerce.CouponCodeSchedule{}}, "schedule.valid_from is required"},
		// 16 (default) + 20 + 20 = 56 > 50
		{"total length over 50", bigcommerce.CodeGenRequest{BatchSize: 1, Prefix: "AAAAAAAAAAAAAAAAAAAA", Suffix: "BBBBBBBBBBBBBBBBBBBB"}, "total code length would be 56"},
		// 16 + 17 + 17 = 50 exactly
		{"total length exactly 50", bigcommerce.CodeGenRequest{BatchSize: 1, Prefix: "AAAAAAAAAAAAAAAAA", Suffix: "BBBBBBBBBBBBBBBBB"}, ""},
		// delimiters count toward the total: 16 + 17 + 17 + 2 = 52
		{"delimiters counted in total", bigcommerce.CodeGenRequest{BatchSize: 1, Prefix: "AAAAAAAAAAAAAAAAA", Suffix: "BBBBBBBBBBBBBBBBB", Delimiter: "-"}, "total code length would be 52"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertErr(t, validateCodeGenRequest(tt.req), tt.wantErr)
		})
	}
}
