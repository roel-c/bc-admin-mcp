# Webhooks

Webhook registrations and recent delivery attempts.

| | |
|---|---|
| **Handlers** | `internal/tools/webhooks/webhook_tools.go` |
| **Client** | `internal/bigcommerce/webhooks.go` |
| **Tests** | `go test ./internal/tools/webhooks` |
| **OAuth scope** | `store_v2_information` for writes, `store_v2_information_read_only` for reads |
| **API detail** | [Reference 6.21](../BC-API-Reference.md#621-webhooks) |

## Limits and behaviour

- `destination` must be HTTPS. This is checked before the API call.
- `headers_json` is a JSON object of string values. Other value types are rejected.
- `channel_id` makes the hook channel-scoped, and can't change after creation.
- `webhooks/update` fetches the hook, merges your fields and PUTs it. It needs at least one of `scope`, `destination`, `is_active` or `headers_json`.
- BigCommerce registers webhooks serially, so create them one at a time.
- Use `webhooks/events` to diagnose failed deliveries.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `webhooks/create` | R1 | Register a new webhook (preview → confirm) | `handleCreate` in `webhook_tools.go` |
| `webhooks/delete` | R3 | Permanently delete a webhook registration (preview → confirm) | `handleDelete` in `webhook_tools.go` |
| `webhooks/events` | R0 | List recent delivery events for a webhook | `handleEvents` in `webhook_tools.go` |
| `webhooks/get` | R0 | Get a single webhook registration by ID | `handleGet` in `webhook_tools.go` |
| `webhooks/list` | R0 | List webhook registrations for the connected store | `handleList` in `webhook_tools.go` |
| `webhooks/update` | R1 | Update a webhook's scope, destination, active status, or headers (preview → confirm) | `handleUpdate` in `webhook_tools.go` |

### Arguments

- `webhooks/create`: `destination*`, `scope*`, `channel_id`, `headers_json`, `is_active`
- `webhooks/delete`: `id*`
- `webhooks/events`: `id*`
- `webhooks/get`: `id*`
- `webhooks/list`: `channel_id`, `is_active`, `scope`
- `webhooks/update`: `id*`, `destination`, `headers_json`, `is_active`, `scope`
<!-- generated:end -->
