# Storefront scripts

Script Manager: inject, change, switch off or remove scripts on the storefront and checkout.

| | |
|---|---|
| **Handlers** | `internal/tools/storefront/scripts.go` |
| **Client** | `internal/bigcommerce/scripts.go` |
| **Tests** | `go test ./internal/tools/storefront` |
| **OAuth scope** | `store_content` |
| **API detail** | [Reference 6.19](../BC-API-Reference.md#619-scripts--content-storefront); quirks: [Script Manager and Handlebars](../BC-API-SPECIFICITY.md#14-storefront-metafields-via-graphql--script-manager) |

## Limits and behaviour

- `list` and `get` leave the script body out and return `has_html`. Pass `include_html=true` to `storefront/scripts/get` for the full body.
- `kind` is `src` (external URL) or `script_tag` (inline HTML). Each body or URL can be up to 65,536 characters.
- **BigCommerce runs Handlebars over the whole inline body.** Any adjacent double-brace pair that isn't a deliberate placeholder breaks the script, often silently.
- `storefront/scripts/toggle` switches `enabled` without touching the body.
- `visibility` is `storefront`, `all_pages`, `checkout` or `order_confirmation`. Scripts that run on checkout (`all_pages` included) also need the Modify Checkout Content scope.

For the JavaScript itself (Storefront GraphQL, product page patterns, checkout constraints), use the external [Stencil Customization Guide](https://github.com/roel-c/bc-stencil-customization-guide/blob/main/INDEX.md). Don't copy it into this repo.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `storefront/scripts/create` | R1 | Inject a new script onto the storefront (preview then confirm) | `handleCreate` in `scripts.go` |
| `storefront/scripts/delete` | R3 | Permanently delete a storefront script (requires confirmed=true) | `handleDelete` in `scripts.go` |
| `storefront/scripts/get` | R0 | Get a single storefront script by UUID | `handleGet` in `scripts.go` |
| `storefront/scripts/list` | R0 | List storefront scripts managed by this API account | `handleList` in `scripts.go` |
| `storefront/scripts/toggle` | R1 | Enable or disable a storefront script without a full update | `handleToggle` in `scripts.go` |
| `storefront/scripts/update` | R1 | Update a storefront script's settings (preview then confirm) | `handleUpdate` in `scripts.go` |

### Arguments

- `storefront/scripts/create`: `name*`, `auto_uninstall`, `b2be_portal`, `channel_id`, `consent_category`, `description`, `enabled`, `html`, `kind`, `load_method`, `location`, `src`, `visibility`
- `storefront/scripts/delete`: `uuid*`
- `storefront/scripts/get`: `uuid*`, `include_html`
- `storefront/scripts/list`: `channel_id`, `direction`, `limit`, `page`, `sort`
- `storefront/scripts/toggle`: `enabled*`, `uuid*`
- `storefront/scripts/update`: `uuid*`, `auto_uninstall`, `consent_category`, `description`, `enabled`, `html`, `load_method`, `location`, `name`, `src`, `visibility`
<!-- generated:end -->
