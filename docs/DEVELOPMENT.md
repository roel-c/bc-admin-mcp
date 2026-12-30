# Development guide

The rules for building tools: tiers, settings, scopes and conventions. For the step-by-step process, see the [workflow](./WORKFLOW.md). For one tool's limits, see its [component page](./README.md#components).

## 1. Tool tiers

| Tier | Use it for | Examples | Behaviour |
|---|---|---|---|
| **R0** Read | Anything that changes nothing | List and get tools | Runs directly |
| **R1** Standard write | Changes that are easy to put right | Product and category updates, metafields | Preview, then `confirmed: true` |
| **R2** High-risk write | Price lists, stock, orders, customer access | Price list records, inventory adjustments, channel status | Same, and the preview states the scope |
| **R3** Destructive | Can't be undone, or moves money | Deletes, capture, void, refund | Same, one resource at a time where possible |
| **R4** Forbidden | Must never run | None registered today | Always blocked |

`catalog/products/update` is R1 even though it can change prices, so look closely at its preview.

Every write uses this one pattern. Don't add separate propose and apply tools or confirmation tokens.

The server blocks only R4 by itself. For R1–R3, [your handler must check `confirmed`](./components/core.md#tiers-and-confirmation).

## 2. Settings and limits

### 2.1 Environment variables

Loaded in `internal/config/config.go`. A value outside its range stops the server from starting.

**BigCommerce**

| Variable | Default | Meaning |
|---|---|---|
| `BC_STORE_HASH` | Required | Store hash |
| `BC_AUTH_TOKEN` | Required | API token. Secret |
| `BC_REQUESTS_PER_SECOND` | `2.0` | Core client throttle. Above 0, up to 30 |
| `BC_QUOTA_SAFETY_BUFFER` | `25` | Pause when this many requests or fewer are left |
| `BC_MAX_RETRIES` | `6` | Attempts per request, 1–20 |
| `BC_PRODUCT_BATCH_SIZE` | `10` | Products per batch PUT, 1–10 |
| `BC_VARIANT_BATCH_SIZE` | `10` | Variants per batch PUT, 1–10 |
| `BC_INVENTORY_BATCH_SIZE` | `10` | Rows per inventory write. No range check |
| `BC_DEFAULT_PAGE_LIMIT` | `250` | Page size for most V3 lists, 1–250 |
| `BC_MAX_TOTAL_RECORDS` | `10000` | Most records `GetAll` fetches. `0` means no limit |
| `BC_DELAY_BETWEEN_CHUNKS_MS` | `500` | Pause between batch chunks |
| `BC_MAX_WRITE_CONCURRENCY` | `1` | Accepted but unused |
| `BC_CACHE_TTL_SECONDS` | `60` | How long a preview's data is kept |
| `BC_B2B_ENABLED` | `false` | Adds the `b2b` tools |
| `BC_UPLOAD_DIR` | Unset | The only folder uploads can read from. Unset turns file uploads off |

**MCP server**

| Variable | Default | Meaning |
|---|---|---|
| `MCP_TRANSPORT` | `stdio` | `stdio`, `streamable-http` or `sse` |
| `MCP_ADDRESS` | `127.0.0.1` | HTTP and SSE only. Must be a loopback address |
| `MCP_PORT` | `8080` | HTTP and SSE only |
| `MCP_AUTH_TOKEN` | Unset | Bearer token. Required for HTTP and SSE. Secret |
| `MCP_SERVER_NAME`, `MCP_SERVER_VERSION` | `bigcommerce-mcp`, `0.1.0` | What the server reports to clients |

### 2.2 BigCommerce quotas

| Plan | Requests per 30 seconds |
|---|---|
| Standard, Plus | 150 |
| Pro | 450 |
| Enterprise | Custom |

The server uses the same conservative defaults on every plan and follows the quota headers.

### 2.3 Concurrency

BigCommerce suggests up to 3 parallel batch writes for products and variants and up to 5 for inventory. Price list records allow **one request per store at a time**. This server writes one request at a time everywhere.

### 2.4 First bulk run

Try at most 5 records first, check them, then scale up.

### 2.5 Tool limits

Each tool's limits are on its [component page](./README.md#components), next to its handler. Check limits before any request to BigCommerce, and return an error that names the limit so the agent can split the call.

## 3. Rules for reads and writes

- Read a record before changing or deleting it.
- Show before and after values for key fields in a bulk preview.
- Know the full set of IDs before a large write.
- Prefer hiding (`is_visible: false`) to deleting a product.
- Never overwrite a product `description` in bulk unless asked.
- Capture, void and refund one order at a time, each with its own confirmation.
- Never change customer passwords unless that is the task.
- Show the price list name and record count before writing prices.

## 4. OAuth scopes

Give each token only what it needs. Most scopes have a `_read_only` form for reads.

| Tools | Scope |
|---|---|
| Products, variants, brands, categories, channel assignments | `store_v2_products` |
| Channels | `store_channel_settings` |
| Channel listings | `store_channel_listings` |
| Localization | Store Translations. Overrides also need International Enhancements on the store |
| Price lists | `store_price_lists` |
| Orders, shipments, refunds | `store_v2_orders` |
| Order payment actions | `store_v2_orders` or `store_v2_transactions` |
| Customers, groups, segments | `store_v2_customers`. Segments are Enterprise only |
| Stored payment instruments | `store_stored_payment_instruments` |
| Promotions and coupons | `store_v2_marketing` |
| Inventory | `store_inventory` |
| Carts | `store_cart` |
| Checkout | `store_checkouts` |
| Storefront scripts | `store_content` |
| Webhooks | `store_v2_information` |
| B2B Edition | The B2B Edition scope |

When BigCommerce returns 403, the error names the likely missing scope. Those hints live in `forbiddenScopeHint` in `internal/bigcommerce/types.go`. Add one when you add an API family.

## 5. Errors

| Status | What a tool should do |
|---|---|
| 400, 422 | Return BigCommerce's message. Don't retry |
| 404 | Say which resource is missing |
| 429, 5xx, timeout | Pass the client's error on. It has already [retried if that was safe](./components/client.md#retries), so don't retry in the handler |

Error parsing is described in [API clients](./components/client.md#errors).

## 6. Naming tools

Use a path that ends in a verb: `<domain>/<resource>/<verb>`, such as `catalog/brands/update`. Add a level for sub-resources: `catalog/products/variants/create`.

| Verb | Use |
|---|---|
| `list`, `get`, `search`, `find` | Reads |
| `create`, `update`, `delete` | One resource |
| `set` | Create or update by a natural key, such as a metafield's namespace and key |
| `bulk_create`, `bulk_set`, `bulk_delete` | Many resources in one call |

Name arguments after BigCommerce's own fields, in snake_case. Don't add a `dry_run` argument: leaving out `confirmed` already does that.

## 7. Writing a handler

1. Validate the arguments. Use the [shared helpers](./components/core.md#handler-helpers), never an unchecked type assertion.
2. Unless `middleware.IsConfirmed(req)`, read what you need and return a preview.
3. Write, then report what changed. Use `partial_success` when only some rows were saved.
4. Return one page per call from list tools, with a way to ask for the next.
5. Echo filters with `shared.SetFilters`, so only the ones the caller set appear.
6. If a later step fails after something was created, name what was created in the error, so nobody repeats the whole call.
7. If BigCommerce repeats the same nested object on every row, list it once and refer to it by ID.

Keep limits in `internal/config` or a named `max…` constant beside the handler.
