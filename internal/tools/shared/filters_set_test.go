package shared

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSetFiltersDropsUnsetValues(t *testing.T) {
	flagged := false
	var nilInts []int
	var nilBool *bool
	got := SetFilters(map[string]any{
		"id":          0,
		"name":        "",
		"ids":         nilInts,
		"empty_ids":   []int{},
		"none":        nil,
		"nil_ptr":     nilBool,
		"page":        2,
		"name_like":   "mcp",
		"channel_ids": []int{1},
		"is_flagged":  &flagged,
	})
	assert.Equal(t, map[string]any{
		"page":        2,
		"name_like":   "mcp",
		"channel_ids": []int{1},
		"is_flagged":  &flagged,
	}, got)
}

func TestSetFiltersNeverNil(t *testing.T) {
	got := SetFilters(map[string]any{"id": 0})
	assert.NotNil(t, got, "serializes as {} rather than null")
	assert.Empty(t, got)
}
