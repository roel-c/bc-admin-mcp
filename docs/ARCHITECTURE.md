# Architecture

How the server works, why it is built this way, and what it doesn't do yet. For file-level detail, open a [component page](./README.md#components).

## The problem

An AI agent managing a store needs hundreds of operations. Registering each one as an MCP tool fails in three ways:

- **Tokens:** hundreds of tool schemas fill the context before any work starts.
- **Accuracy:** agents pick the wrong tool more often as the visible list grows.
- **Round trips:** updating 87 products one call at a time takes 87 turns.

The server answers with two visible tools, a hierarchy to search, and batch work done on the server.

## The parts

```
 AI client (Cursor, Claude, ...)
        │  JSON-RPC over stdio
        ▼
 ┌──────────────────────────────────────────────┐
 │ MCP server        internal/server            │
 │   discover_tools ─┐                          │
 │   execute_tool ───┤                          │
 │                   ▼                          │
 │ Registry          internal/discovery         │
 │   category tree + every tool's handler       │
 │                   │                          │
 │ Tier check        internal/middleware        │
 │                   ▼                          │
 │ Domain handlers   internal/tools/<domain>    │
 │   validate → preview or write → JSON         │
 │       │                    │                 │
 │ Session cache         API clients            │
 │ internal/session      internal/bigcommerce   │
 └────────────────────────────┬─────────────────┘
                              ▼
        BigCommerce V2, V3, GraphQL Admin, B2B Edition
```

| Part | Job | Detail |
|---|---|---|
| Registry | Holds the category tree and every tool. Serves both meta-tools | [Core](./components/core.md#discovery-registry) |
| Tier check | Blocks R4 | [Core](./components/core.md#tiers-and-confirmation) |
| Domain handlers | Validate arguments, preview, write, shape the response | [Component map](./README.md#components) |
| Session cache | Keeps what a preview fetched, so the confirm can reuse it | [Core](./components/core.md#session-cache) |
| API clients | Throttle, retry, paginate, batch, parse errors | [API clients](./components/client.md) |

It is one process with no database or queue. The only state is the in-memory session cache. Each process serves one store.

## Life of a call

**1. Find the tool.** `discover_tools` returns the children of a category, or searches paths and summaries when given a `query`. Each result is a short stub: path, type, summary and tier. Asking for one tool by its exact path also returns its description and arguments. An agent that already knows both skips this step.

**2. Preview.** The agent calls `execute_tool` with the path and arguments:

```json
{ "tool_path": "catalog/brands/update",
  "arguments": { "brand_id": 12, "page_title": "Acme tools" } }
```

1. The registry finds the tool. An unknown path returns suggestions.
2. The tier check blocks R4.
3. The handler validates the arguments. Batch limits are checked here, before any request to BigCommerce.
4. `confirmed` is missing, so the handler reads what it needs and returns a preview. Nothing is written.

**3. Confirm.** After the user approves, the agent sends the same arguments plus `"confirmed": true`. The handler writes and reports what changed. Bulk tools return `partial_success` when only some rows were saved.

Every call is logged to stderr with its real tool path, tier and duration.

## Design decisions

### Two meta-tools instead of hundreds

| Approach | Starting cost | Trade-off |
|---|---|---|
| Register every tool | About 40,000 tokens for 80 to 100 tools | Simple, but fills the context |
| A few composite tools per area | About 3,000 | Large, vague schemas |
| **Two meta-tools and a hierarchy** | **About 600** | Extra calls to find a tool |

Token figures are estimates.

Full schemas aren't hidden, only delayed: asking for a tool by its exact path returns its description and arguments, usually under 1 KB.

### Tools follow tasks, not endpoints

One tool can cover several API calls. `catalog/products/update` finds products by ID, SKU, name or category, batches the writes and reports per-product results. `b2b/quotes/convert_to_order` runs a whole checkout for up to 10 quotes. Where BigCommerce's own endpoint is already the right size, the tool mirrors it.

### Preview, then confirm

Writes use a `confirmed` argument rather than MCP's built-in elicitation, because it works in every client and lets the agent explain the preview.

**It is enforced in each handler, not centrally.** The registry only checks that a write tool's schema has the argument. That is why every write tool needs a test for its preview path. `confirmed` also doesn't prove that a person agreed.

### Cache between preview and confirm

The confirm often needs the data its preview fetched. Entries live for 60 seconds by default, are separated by MCP session, and are deleted after a successful write. Keys must include everything that affects the result: `catalog/products/update` hashes its targeting, fields and channels, so changed arguments never reuse old data.

### Slow by default

The core client sends 2 requests a second, one write at a time, and pauses when 25 or fewer requests are left in BigCommerce's quota window. BigCommerce allows more. This protects live stores from an agent moving too fast.

### Errors are results

A BigCommerce error comes back as a tool result with `IsError: true` and a readable message, so the agent can correct itself. Rate limits are retried first. So are timeouts and 5xx responses, but only when repeating the request is safe. A create that may already have worked is [sent once](./components/client.md#retries), and the error says to check before trying again.

### Small responses

Everything a tool returns fills the agent's context. List tools return one page per call and say whether there is more. Repeated nested data is listed once and referred to by ID.

### No raw GraphQL

Localization needs the GraphQL Admin API. Those tools send fixed queries and take plain IDs. No tool passes arbitrary GraphQL through.

### Go and mcp-go

Go gives a single small binary with low memory use. `mark3labs/mcp-go` was chosen for its built-in HTTP and SSE transports and its schema builders. Handlers use a plain function signature, so changing the library would mostly affect `internal/server` and `cmd/server`.

## Testing

| Level | What it covers | Command |
|---|---|---|
| Handlers | Arguments, previews, confirms and rejections, against gomock mocks | `go test ./internal/tools/...` |
| API clients | Requests and parsing, against a fake transport | `go test ./internal/bigcommerce` |
| Registration | Every tool is reachable, and every write declares `confirmed` | `go test ./internal/server -run TestFullRegistration` |
| MCP protocol | Both meta-tools through a real in-process MCP client | `go test ./internal/server -run TestMCPWireProtocol` |
| Docs | Tool tables, tool paths and links | `go test ./internal/server -run TestDocs` |
| Credentials and scopes | One read per domain on a live store | `make smoke`, `make smoke-msf` |
| End to end | Real data in every domain, on request only | [Surface check](./SURFACE-CHECK.md) |

Only the last two need credentials. Each domain package defines the API methods it needs in `interfaces.go`. The real client satisfies that interface, and tests use a mock.

## Known limitations

- **An unconfirmed write needs a check.** After a timeout or 5xx on a POST, the server reports that it may have been applied, but can't say whether it was.
- **No price range check.** A wrong price is only caught in the preview or by BigCommerce.
- **Batch writes are sequential.** `BC_MAX_WRITE_CONCURRENCY` is accepted but unused.
- **B2B lists have no record ceiling.** `BC_MAX_TOTAL_RECORDS` applies only to the core client.
- **One store per process.** Run one server for each store.
- **No audit log, metrics or tracing.** Logs hold the tool path, tier and duration, not what changed.
- **HTTP and SSE are untested in production,** including session separation between clients. They have no inbound rate limit.

Security-specific items are in [Security](./SECURITY.md).

## Not built yet

These areas of the API have no tools: store information and SEO settings, content pages, redirects and themes. Tax and shipping setup are left out on purpose. To add an area, follow the [workflow](./WORKFLOW.md).
