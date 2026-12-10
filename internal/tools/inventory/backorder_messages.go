package inventory

import (
	"bytes"
	"encoding/json"
)

// dedupeBackorderMessages compacts inventory read results. BigCommerce embeds
// the full backorder message object (id, name, message, is_default and two
// timestamps, ~190 characters) in the settings of every item at every
// location, and it is usually the same store-default message each time. Each
// embedded object is replaced by settings.backorder_message_id, and every
// distinct message is returned once in the second result, keyed by id and
// without its timestamps. A null backorder_message is dropped.
//
// Rows that do not decode are returned unchanged, so a shape change on
// BigCommerce's side degrades to the old verbose output rather than an error.
func dedupeBackorderMessages(rows []json.RawMessage) ([]any, map[string]any) {
	out := make([]any, len(rows))
	messages := map[string]any{}
	for i, raw := range rows {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber() // keep ids and quantities exactly as sent
		var v any
		if err := dec.Decode(&v); err != nil {
			out[i] = raw
			continue
		}
		out[i] = compactBackorderMessages(v, messages)
	}
	return out, messages
}

func compactBackorderMessages(v any, messages map[string]any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if k != "backorder_message" {
				t[k] = compactBackorderMessages(child, messages)
				continue
			}
			switch msg := child.(type) {
			case nil:
				delete(t, k)
			case map[string]any:
				id, ok := msg["id"].(json.Number)
				if !ok {
					continue // unexpected shape: leave it as BigCommerce sent it
				}
				if _, seen := messages[id.String()]; !seen {
					entry := map[string]any{}
					for _, f := range []string{"name", "message", "is_default"} {
						if fv, has := msg[f]; has {
							entry[f] = fv
						}
					}
					messages[id.String()] = entry
				}
				delete(t, k)
				t["backorder_message_id"] = id
			}
		}
		return t
	case []any:
		for i := range t {
			t[i] = compactBackorderMessages(t[i], messages)
		}
		return t
	default:
		return v
	}
}

// withBackorderMessages adds the deduplicated messages to a response, only
// when there are any.
func withBackorderMessages(out map[string]any, messages map[string]any) map[string]any {
	if len(messages) > 0 {
		out["backorder_messages"] = messages
	}
	return out
}
