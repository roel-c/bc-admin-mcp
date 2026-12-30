# Working in this repository

Go MCP server for the BigCommerce Management API. It exposes two meta-tools, `discover_tools` and `execute_tool`, in front of a registry of tools.

If you are **operating a store** through this server, read [docs/AGENT.md](./docs/AGENT.md) instead.

## Find your way

1. Open the component map in [docs/README.md](./docs/README.md#components).
2. Read only the page for the area you're changing. It lists the files, tests, limits and every tool's handler.
3. Start from the handler named there.

If you know the tool path, search for it directly:

```bash
grep -rn 'catalog/brands/update' docs/components internal/tools
```

Don't load `docs/BC-API-Reference.md` or `docs/BC-API-SPECIFICITY.md` whole. [Print one section](./docs/README.md#reading-long-files).

## Layout

| Path | Holds |
|---|---|
| `internal/tools/<domain>/` | Tool definitions and handlers |
| `internal/bigcommerce/` | HTTP clients, API types and one file of methods per resource |
| `internal/server/server.go` | Category tree and tool wiring |
| `internal/discovery/`, `middleware/`, `session/`, `config/` | [Core](./docs/components/core.md) |
| `docs/components/` | One page per component |

## Rules

- **Every write previews first.** R1–R3 handlers must return a preview unless `middleware.IsConfirmed(req)`. The server doesn't enforce this for you, so test it.
- **Keep responses small.** List tools return one page per call and say whether there's more.
- **Never write to a live store** unless you were asked to. Tests need no credentials.
- **Never commit** `.env`, credentials or store data.
- New endpoints follow [docs/WORKFLOW.md](./docs/WORKFLOW.md). Tiers, caps and scopes are in [docs/DEVELOPMENT.md](./docs/DEVELOPMENT.md).

## Before you finish

```bash
make docs                 # after adding or changing a tool
go build ./... && go vet ./... && go test ./...
make lint
```

The running MCP server doesn't reload. After `make build`, the user has to restart it.
