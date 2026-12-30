# API clients

The HTTP layer under every tool: throttling, retries, pagination, batching and error parsing.

| Client | Files | Used by |
|---|---|---|
| Core REST (V2 and V3) | `internal/bigcommerce/client.go` | Every domain except B2B |
| GraphQL Admin | `internal/bigcommerce/graphql.go` | [Localization](./localization.md) |
| B2B Edition | `internal/bigcommerce/b2b_client.go` | The B2B components |
| Types and errors | `internal/bigcommerce/types.go` | All of them |

Each domain adds its typed methods in its own file, such as `orders.go` or `b2b_quotes.go`. Tests: `go test ./internal/bigcommerce`.

## Core and B2B compared

| | Core client | B2B client |
|---|---|---|
| Base URL | `https://api.bigcommerce.com/stores/{hash}/v2` or `/v3` | `https://api-b2b.bigcommerce.com/api/v3/io` |
| Headers | `X-Auth-Token` | `X-Auth-Token` and `X-Store-Hash` |
| Throttle | `BC_REQUESTS_PER_SECOND` (2/s) | Fixed at 1/s |
| Watches quota headers | Yes: pauses when `BC_QUOTA_SAFETY_BUFFER` (25) or fewer requests are left | No |
| On 429 | Waits for the reset header, or 5 s without one | Exponential backoff |
| On 5xx or network error | Exponential backoff, 60 s at most, for [requests that are safe to repeat](#retries) | Same |
| Attempts | `BC_MAX_RETRIES` (6) | Same |
| Response limit | 50 MB | 50 MB |
| Request timeout | 30 s | 30 s |
| Fetch every page | `GetAll`: `page` and `limit`, stops at `BC_MAX_TOTAL_RECORDS` (10,000) and logs a warning | `B2BGetAll`: `offset` and `limit` of 100, **no ceiling** |

The two clients don't share a quota. B2B invoices, receipts and payment records add `/ip` to the base URL.

## Retries

After a timeout, dropped connection or 5xx, the server can't tell whether a request was applied. So what happens depends on whether repeating it is safe:

| Request | After 429 | After a timeout or 5xx |
|---|---|---|
| GET, PUT, DELETE | Retried | Retried |
| POST | Retried | **Sent once.** Returns `UncertainWriteError`, which tells the agent to check the resource first |
| POST that only reads, such as GraphQL queries and refund quotes | Retried | Retried |
| `PUT /v2/orders/{id}` | Retried | **Sent once**, because products without an ID are added to the order |

A 429 is always safe to retry, because BigCommerce rejected the request without processing it. So is a request whose connection never opened.

The rules live in `retry.go`. Use `withReplaySafe(ctx, true)` for a new POST that only reads, and `withReplaySafe(ctx, false)` for a PUT that adds something each time.

A repeated DELETE can return 404 when the first one worked.

## Batch writes

`BatchPut(ctx, path, items, batchSize)` sends chunks one after another with a 0.5 s pause (`BC_DELAY_BETWEEN_CHUNKS_MS`). It carries on after a failed chunk and returns a `BatchResult` with counts and errors. `BC_MAX_WRITE_CONCURRENCY` is accepted but unused.

`PostMultipart` and `B2BPostMultipart` upload one file.

## Errors

A 4xx becomes an `*APIError`. Its `Error()` and `SafeError()` are the same: status, BigCommerce's own message (500 characters at most) and, where it helps, a hint naming the missing OAuth scope. Raw bodies are never returned.

The parser understands three shapes: V3 (`title`, `detail`, `errors`), V2 (`[{status, message}]`) and B2B (`data.errMsg`, or messages per field). A new shape needs a new branch in `parsedDetail`.

`ParsePartialBulkFailure` in `pricelists.go` handles price record writes that save some rows and reject others.

## Adding a method

1. Add the types and the call in the domain's file.
2. Add it to the domain's `interfaces.go`. A compile-time check keeps the client and interface in step.
3. Regenerate the mock where the package has one (see [Workflow, step 3](../WORKFLOW.md#3-implement-all-layers-in-this-order)).
4. Test against a fake transport with `NewClientWithHTTPClient` or `NewB2BClientWithHTTPClient`.

Some BigCommerce fields switch between string and number. Use a tolerant type such as `flexString` (`b2b_roles.go`).
