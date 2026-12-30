# Security

What the server protects against, what it doesn't, and the findings behind each control.

The original review was done on 2026-04-13 as an automated audit plus manual review. This page describes the code as it is now.

## Supported setup

- You run the server locally, and your MCP client starts it over `stdio`.
- You use your own API account for each store, with the fewest scopes that work.
- B2B tools are off unless `BC_B2B_ENABLED=true`.
- File uploads are off unless `BC_UPLOAD_DIR` is set.

HTTP and SSE only start on a loopback address with a bearer token. Hosted, shared or internet-facing use isn't supported.

> **`confirmed: true` is not authorization.** It shows that the caller asked twice, not that a person agreed. Approval is the job of you and your MCP client.

Your MCP client may keep tool arguments and results. Send sensitive values only when a task needs them.

## Threats and controls

| Threat | Control | Where |
|---|---|---|
| Malformed arguments crash the server | Checked type assertions, plus panic recovery on the server | Handlers, `internal/server/server.go` |
| A write runs without a preview | Every write must declare `confirmed`, or the server won't start. Each handler checks it, and tests cover it. **Not enforced centrally** | `internal/discovery/registry.go`, handlers |
| A forbidden tool runs | R4 is blocked before the handler | `internal/middleware/tiers.go` |
| Someone else reaches the HTTP endpoint | Loopback address only, required bearer token, constant-time comparison | `internal/config/config.go`, `internal/middleware/auth.go` |
| A huge response fills memory | 50 MB limit on each response | API clients |
| A huge list fills memory | `GetAll` stops at `BC_MAX_TOTAL_RECORDS` (10,000). **B2B lists have no such limit** | `internal/bigcommerce/client.go` |
| The cache grows without end | 1,000 entries per session and 100 sessions, oldest dropped first | `internal/session/cache.go` |
| Secrets leak through errors | Raw response bodies are never returned. Messages are cut at 1,000 characters | `internal/bigcommerce/types.go`, `internal/tools/shared` |
| Uploads read other files | Only regular files inside `BC_UPLOAD_DIR`, after resolving the path | `shared.ResolveUploadPath` |
| Payment tokens are exposed | Stored instrument tokens are redacted unless two extra arguments are given | `internal/tools/customers` |
| Bad settings cause odd behaviour | Range checks at startup | `internal/config/config.go` |
| Secrets are committed | `.gitignore` excludes `.env` and the binary | `.gitignore` |
| Known vulnerabilities in dependencies | govulncheck and Dependabot | `.github/` |

## Open risks

| Risk | Effect | What helps today |
|---|---|---|
| **No price range check** | A wrong price can be written to every targeted product | Read the preview. BigCommerce does its own validation |
| **A write can end unconfirmed** | After a timeout or 5xx on a create, nobody knows whether it was applied. Sending it again could duplicate it | The server doesn't resend it, and the error says to check first |
| **Confirmation is per handler** | A new tool that forgets the check writes at once | A preview test for every write tool |
| **No audit log** | Logs show the tool, tier and duration, not what changed | BigCommerce's own store logs |
| **Any scope the token has can be used** | A broad token means broad damage | Separate, narrow tokens |

## Before any hosted use

None of this exists yet: rate limits on incoming requests, per-user sign-in, a CORS policy, tested session separation, an audit log, and support for more than one store.

## Findings from the review

| ID | Severity | Finding | Now |
|---|---|---|---|
| S1 | Critical | Unchecked type assertions could crash the server | Fixed |
| S2 | Critical | Response size was unlimited | Fixed: 50 MB |
| S3 | Critical | HTTP and SSE had no authentication | Fixed: bearer token, and later loopback only |
| S4 | High | A percentage price tool could set negative prices | **No longer applies.** That tool was removed, along with its limits. `catalog/products/update` sets exact values without a range check, see [open risks](#open-risks) |
| S5 | High | Pagination had no ceiling | Fixed for the core client. **Open for B2B lists** |
| S6 | High | Confirmation isn't enforced centrally | Reduced: checked at startup and in handlers |
| S7 | Medium | Settings weren't validated | Fixed |
| S8 | Medium | The cache had no size limit | Fixed |
| S9 | Medium | Errors could leak response bodies | Fixed |
| S10 | Low | The throttle timer couldn't be stopped | Fixed: `Client.Close()` stops it |
| S11 | Low | No TLS certificate pinning | Accepted: normal for this kind of client |
| S12 | Low | Expired cache entries aren't removed on a timer | Accepted: removed when the cache fills |
