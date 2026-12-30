# BigCommerce MCP Server

A Model Context Protocol (MCP) server that lets AI agents manage a BigCommerce store. Built in Go with [mark3labs/mcp-go](https://github.com/mark3labs/mcp-go).

It covers catalog, orders, customers, promotions, inventory, storefront scripts, webhooks, carts and checkout, plus an optional B2B Edition domain. Your agent sees only two tools, `discover_tools` and `execute_tool`, and finds the rest on demand. That keeps the starting prompt near 600 tokens instead of loading more than 360 tool schemas.

**Repository:** [github.com/roel-c/bc-admin-mcp](https://github.com/roel-c/bc-admin-mcp)

## Where to go next

| I want to... | Go to |
|---|---|
| Set up the server | [Quick start](#quick-start), below |
| Find a tool, its arguments or its code | [Component map](./docs/README.md#components) |
| Point an agent at a store | [Agent guide](./docs/AGENT.md) |
| Understand the design | [Architecture](./docs/ARCHITECTURE.md) |
| Change the code | [AGENTS.md](./AGENTS.md), then [Workflow](./docs/WORKFLOW.md) |
| See every page | [Documentation index](./docs/README.md) |

## Quick start

You need Go **1.27.5** or newer, and a BigCommerce store-level API account.

1. Clone the repository and create your config:

   ```bash
   git clone https://github.com/roel-c/bc-admin-mcp.git && cd bc-admin-mcp
   cp .env.example .env
   ```

2. Set `BC_STORE_HASH` and `BC_AUTH_TOKEN` in `.env`. Give the API account only the [scopes](./docs/DEVELOPMENT.md#4-oauth-scopes) you need.

3. Build the server:

   ```bash
   make build
   ```

4. Point your MCP client at `scripts/launch-mcp.sh`, which loads `.env` and starts the server. For Cursor, put this in `.cursor/mcp.json` ([template](./scripts/cursor-mcp.json.example)):

   ```json
   {
     "mcpServers": {
       "bigcommerce": {
         "command": "/absolute/path/to/bc-admin-mcp/scripts/launch-mcp.sh"
       }
     }
   }
   ```

5. Ask your agent to call `discover_tools` with an empty path. It should list `catalog`, `orders`, `customers`, `marketing`, `inventory`, `storefront`, `webhooks` and `carts`.

**Restart the server after changing `.env` or rebuilding.** The running process reloads neither. In Cursor, disable and enable the server, or quit and reopen Cursor.

### Optional features

| Setting | Turns on |
|---|---|
| `BC_B2B_ENABLED=true` | The `b2b` tools. Needs B2B Edition and its API scope. See the [B2B guide](./docs/B2B.md) |
| `BC_UPLOAD_DIR=/path` | File uploads for B2B company attachments and coupon code imports, only from that folder. Keep anything sensitive out of it |

All settings are listed in the [development guide](./docs/DEVELOPMENT.md#21-environment-variables).

## Calling a tool

To see a tool's arguments, call `discover_tools` with its exact path. Pass the tool's path in `tool_path`, and its parameters inside `arguments`:

```json
{
  "tool_path": "catalog/products/metafields/set",
  "arguments": {
    "product_id": 19402,
    "namespace": "my_integration",
    "key": "external_ref",
    "value": "pim-12345"
  }
}
```

Writes return a preview first. Send the same call again with `"confirmed": true` inside `arguments` to apply it.

| Tier | Kind of tool | What happens |
|---|---|---|
| R0 | Read | Runs straight away |
| R1 | Standard write | Preview, then confirm |
| R2 | High-risk write, such as price lists and stock | Preview, then confirm |
| R3 | Destructive, such as most deletes and refunds | Preview, then confirm |
| R4 | Forbidden | Always blocked |

## Using it safely

- **`confirmed: true` doesn't prove a person agreed.** It is a technical gate. Review each preview and approve the change before your agent sends it.
- Use a separate API account for each store, with the fewest scopes that work. Never reuse broad production credentials.
- Start with reads, then small batches.
- Never commit `.env`, and keep credentials out of `.cursor/mcp.json`. If a token leaks, rotate it straight away.
- Your MCP client may keep tool arguments and results in chat history or telemetry. Leave out passwords, payment data and other sensitive values.
- **The server doesn't check that prices are sensible.** Check them in the preview.

Running locally over `stdio` is the supported setup. HTTP and SSE exist but only on a loopback address with a bearer token, and hosted use isn't supported. See [Security](./docs/SECURITY.md).

## Development

```bash
make build      # build the binary
make test       # run the tests (no credentials needed)
make lint       # golangci-lint
make vuln       # govulncheck
make docs       # regenerate the tool tables
```

Install the linters once with `make tools-install`, and again after a Go version change. CI runs build, vet, tests, lint and govulncheck on every pull request. The golangci-lint version is pinned in the Makefile, `.golangci.yml` and the CI workflow, so change all three together.

```
cmd/server/              Entry point
internal/
  server/                Category tree and tool wiring
  discovery/             The two meta-tools and the tool registry
  middleware/            Tiers, confirmation, auth, logging
  session/               Preview-to-confirm cache
  config/                Environment variables
  bigcommerce/           API clients and types
  tools/<domain>/        Tool definitions and handlers
docs/components/         One page per component
scripts/                 Launcher, live smoke checks and one-off probes
```

## How this repo relates to BigCommerce `mcp-proxy`

If you also have the **`mcp-proxy`** monorepo open (for example side-by-side in a multi-root workspace), note that it is a **different system**:

| | **This repo (`bc-admin-mcp`)** | **BigCommerce `mcp-proxy`** |
|--|-------------------------------|------------------------------|
| **Role** | Standalone MCP server you run locally (stdio / streamable HTTP) | Hosted **gateway** between agents and **internal** BC services |
| **Tools** | Implemented here in Go; talks to **Management REST** with `X-Auth-Token` | Registered in-process; GraphQL, gRPC, Blaze, storefront flows, OAuth, Redis, LaunchDarkly (see that repo’s `docs/architecture.md`) |
| **Build** | `make build` in this directory only | `make build` / `goreman start` inside **`mcp-proxy`** only |

There is **no code or runtime dependency** between the two: you do **not** need `mcp-proxy` checked out or running to build or use this server. Opening both folders together is an editor convenience, not a combined product.
