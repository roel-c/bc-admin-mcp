package inventory

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const msg1 = `{"id":1,"name":"Sample Message","message":"Backorder to save your inventory!","is_default":true,"created_at":"2026-01-16T00:47:09Z","updated_at":"2026-09-10T05:38:21Z"}`
const msg7 = `{"id":7,"name":"Ships later","message":"Ships in 2 weeks","is_default":false,"created_at":"2026-02-01T00:00:00Z","updated_at":"2026-02-01T00:00:00Z"}`

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

// inventory/items/list and items/get shape: settings sit under locations[].
func TestDedupeBackorderMessagesNestedLocations(t *testing.T) {
	row := json.RawMessage(`{"identity":{"sku":"A","variant_id":185},"locations":[` +
		`{"location_id":1,"settings":{"backorder_limit":0,"backorder_message":` + msg1 + `}},` +
		`{"location_id":5,"settings":{"backorder_limit":0,"backorder_message":` + msg1 + `}},` +
		`{"location_id":6,"settings":{"backorder_limit":3,"backorder_message":` + msg7 + `}}]}`)

	items, messages := dedupeBackorderMessages([]json.RawMessage{row})
	assert.JSONEq(t, `{"identity":{"sku":"A","variant_id":185},"locations":[`+
		`{"location_id":1,"settings":{"backorder_limit":0,"backorder_message_id":1}},`+
		`{"location_id":5,"settings":{"backorder_limit":0,"backorder_message_id":1}},`+
		`{"location_id":6,"settings":{"backorder_limit":3,"backorder_message_id":7}}]}`, marshal(t, items[0]))
	assert.JSONEq(t, `{"1":{"name":"Sample Message","message":"Backorder to save your inventory!","is_default":true},`+
		`"7":{"name":"Ships later","message":"Ships in 2 weeks","is_default":false}}`, marshal(t, messages),
		"each message once, timestamps dropped")
}

// inventory/locations/items/list shape: settings sit on the row itself.
func TestDedupeBackorderMessagesFlatSettingsAndNull(t *testing.T) {
	rows := []json.RawMessage{
		json.RawMessage(`{"identity":{"variant_id":185},"settings":{"backorder_message":` + msg1 + `}}`),
		json.RawMessage(`{"identity":{"variant_id":186},"settings":{"backorder_message":null}}`),
	}
	items, messages := dedupeBackorderMessages(rows)
	assert.JSONEq(t, `{"identity":{"variant_id":185},"settings":{"backorder_message_id":1}}`, marshal(t, items[0]))
	assert.JSONEq(t, `{"identity":{"variant_id":186},"settings":{}}`, marshal(t, items[1]))
	assert.Len(t, messages, 1)
}

func TestDedupeBackorderMessagesKeepsNumbersAndOddShapes(t *testing.T) {
	rows := []json.RawMessage{
		json.RawMessage(`{"variant_id":9007199254740993,"settings":{"backorder_message":{"name":"no id"}}}`),
		json.RawMessage(`not json`),
	}
	items, messages := dedupeBackorderMessages(rows)
	assert.JSONEq(t, `{"variant_id":9007199254740993,"settings":{"backorder_message":{"name":"no id"}}}`, marshal(t, items[0]),
		"large integers survive, and a message without an id is left as sent")
	assert.Equal(t, json.RawMessage(`not json`), items[1], "undecodable rows pass through unchanged")
	assert.Empty(t, messages)
}
