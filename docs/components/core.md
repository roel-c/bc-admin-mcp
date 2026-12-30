# Core: server, discovery and safety

Everything a tool call passes through before it reaches a domain handler: startup, config, the two meta-tools, tiers, logging and the session cache.

| Part | Files | Tests |
|---|---|---|
| Entry point and transports | `cmd/server/main.go` | |
| Config and env vars | `internal/config/config.go` | `go test ./internal/config` |
| Server wiring | `internal/server/server.go` | `go test ./internal/server` |
| Registry and meta-tools | `internal/discovery/registry.go`, `search.go` | `go test ./internal/discovery` |
| Tiers, bearer auth, logging | `internal/middleware/tiers.go`, `auth.go`, `logging.go` | `go test ./internal/middleware` |
| Session cache | `internal/session/cache.go` | `go test ./internal/session` |
| Handler helpers | `internal/tools/shared/` | `go test ./internal/tools/shared` |

## Startup

`main` loads config, then `bcserver.New` builds the clients, the cache and the registry. `registerCategories` adds the navigation tree and `registerTools` calls each domain's `RegisterTools(reg)`. Only the two meta-tools are given to the MCP library. Everything else stays in the registry.

The `b2b` root and its client exist only when `BC_B2B_ENABLED=true`.

## Discovery registry

A tool is a `ToolDef`: `Path`, `Tier`, `Summary`, `Description`, `Tool` (the MCP schema) and `Handler`.

**`discover_tools(path, query)`** returns stubs with `path`, `type`, `summary` and, for tools, `tier`.

| Input | Result |
|---|---|
| Empty path | The root categories |
| Category path | Its children |
| Exact tool path | That tool, plus its `description` and `input_schema` |
| `query`, with an optional `path` as scope | Matches on path and summary (`search.go`) |
| Unknown path | An error with did-you-mean suggestions |

Only the exact-path form returns arguments. Listings and searches stay short on purpose.

**`execute_tool(tool_path, arguments)`** finds the tool, blocks R4, checks that `arguments` is an object, calls the handler and logs the real tool path, tier and duration.

Registration rules:

- An R1–R3 tool without a `confirmed` argument panics at startup.
- Every category needs at least one child, and every tool's parent path must be registered.
- Category and tool summaries are 150 characters at most.

The last two are enforced by `internal/server/registration_audit_test.go`.

## Tiers and confirmation

[What each tier means](../DEVELOPMENT.md#1-tool-tiers). In code:

| Check | Where | What it does |
|---|---|---|
| `TierEnforcer.Check` | `execute_tool` | Blocks R4. **Nothing else** |
| `validateConfirmedParam` | Registration | Checks that the schema has `confirmed` |
| `middleware.IsConfirmed(req)` | Each write handler | Returns a preview unless `confirmed` is `true` |

So a new write handler that forgets `IsConfirmed` writes without a preview. Every write tool needs a test for its preview path.

Preview responses use `"status": "pending_confirmation"` or `"status": "preview"`, depending on the domain.

## Session cache

Lets a confirm reuse what its preview fetched.

- One cache per MCP session, `"default"` over stdio. `Store.ForContext(ctx)` finds it.
- 60 s lifetime (`BC_CACHE_TTL_SECONDS`), 1,000 entries per session, 100 sessions. The oldest entry or session is dropped first.
- `session.CacheOrFetch(cache, key, fetch)` is the usual pattern. Errors aren't cached.
- Put everything that changes the result into the key, and delete the entry after a successful write.
- Expired entries are removed when the cache fills up, not on a timer.

## Transports

| `MCP_TRANSPORT` | Use | Requirements |
|---|---|---|
| `stdio` (default) | The supported setup: your MCP client starts the server | None |
| `streamable-http`, `sse` | Implemented, not tested in production | `MCP_AUTH_TOKEN` set, and `MCP_ADDRESS` a loopback address |

The server refuses to start on a non-loopback address. Bearer tokens are compared in constant time. All logs go to stderr as JSON.

## Handler helpers

| Helper | Use |
|---|---|
| `shared.ToolError`, `ToolErrorJSON`, `ToolJSON` | Build results. `ToolError` cuts text at 1,000 characters |
| `shared.ExtractFilters`, `SearchFilter` | Turn arguments into BigCommerce query parameters |
| `shared.SetFilters` | Echo only the filters the caller set |
| `shared.ReadBool`, `ReadPositiveInt`, `RequiredNonEmptyStringIDs`, `OptionalStringIDs`, `ReadOptionalUnixTime` | Typed argument reads |
| `shared.ParseOptionalPermissionSet` | Validate a metafield `permission_set` |
| `shared.ResolveUploadPath`, `ReadUploadFile` | Read files only from inside `BC_UPLOAD_DIR` |

## Server tests

| Test file | Checks |
|---|---|
| `registration_audit_test.go` | Roots, parents, summaries, `confirmed`, and the B2B gate |
| `mcp_wire_protocol_test.go` | Both meta-tools through a real in-process MCP client, without network access |
| `docs_sync_test.go` | Generated tables, tool paths and links in these docs |
