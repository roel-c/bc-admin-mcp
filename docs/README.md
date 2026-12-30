# Documentation

Start with the task you have. Each page stands alone, so open one instead of reading them in order.

## Find the right page

| I want to... | Read |
|---|---|
| Install and run the server | [Project README](../README.md) |
| Operate a store through the tools | [Agent guide](./AGENT.md) |
| Understand how the system works | [Architecture](./ARCHITECTURE.md) |
| Change or debug one area | Its component page, below |
| Find a tool's arguments or limits | Its component page, below |
| Add an endpoint or tool | [Workflow](./WORKFLOW.md), then the [rules](./DEVELOPMENT.md) |
| Look up tiers, env vars or OAuth scopes | [Development guide](./DEVELOPMENT.md) |
| Work with B2B Edition | [B2B guide](./B2B.md) |
| Work with several storefronts | [MSF guide](./MSF.md) |
| Run an end-to-end check of a live store | [Surface check](./SURFACE-CHECK.md) |
| Look up a BigCommerce endpoint | [API reference](./BC-API-Reference.md), one section at a time |
| Understand odd BigCommerce behaviour | [API quirks](./BC-API-SPECIFICITY.md), one section at a time |
| Review security | [Security](./SECURITY.md) |

## Components

### Shared parts

| Component | Covers |
|---|---|
| [Core](./components/core.md) | Startup, config, discovery, tiers, session cache, transports, shared helpers |
| [API clients](./components/client.md) | Throttling, retries, pagination, batching, errors |

### Tool domains

<!-- generated:begin (make docs) -->
| Component | Tool paths | Tools | Handlers |
|---|---|---|---|
| [Products and variants](./components/products.md) | `catalog/products`, `catalog/variants` | 40 | `internal/tools/catalog/` |
| [Categories](./components/categories.md) | `catalog/categories`, `catalog/products/assign_categories`, `catalog/products/unassign_categories` | 16 | `internal/tools/catalog/` |
| [Brands](./components/brands.md) | `catalog/brands` | 10 | `internal/tools/catalog/` |
| [Channels and MSF](./components/channels.md) | `catalog/channels`, `catalog/products/channel_assignments`, `catalog/products/channel_summary` | 11 | `internal/tools/catalog/` |
| [Localization](./components/localization.md) | `catalog/localization` | 16 | `internal/tools/catalog/` |
| [Price lists](./components/pricelists.md) | `catalog/pricelists` | 14 | `internal/tools/catalog/` |
| [Orders](./components/orders.md) | `orders` | 31 | `internal/tools/orders/` |
| [Customers](./components/customers.md) | `customers` | 48 | `internal/tools/customers/` |
| [Promotions and coupons](./components/promotions.md) | `marketing` | 25 | `internal/tools/promotions/` |
| [Inventory](./components/inventory.md) | `inventory` | 14 | `internal/tools/inventory/` |
| [Carts and checkout](./components/carts.md) | `carts` | 18 | `internal/tools/carts/` |
| [Storefront scripts](./components/storefront.md) | `storefront` | 6 | `internal/tools/storefront/` |
| [Webhooks](./components/webhooks.md) | `webhooks` | 6 | `internal/tools/webhooks/` |
| [B2B companies and users](./components/b2b-companies.md) | `b2b/companies`, `b2b/channels` | 41 | `internal/tools/b2b/` |
| [B2B quotes and orders](./components/b2b-quotes-orders.md) | `b2b/quotes`, `b2b/orders` | 21 | `internal/tools/b2b/` |
| [B2B invoices and payments](./components/b2b-payments.md) | `b2b/invoices`, `b2b/receipts`, `b2b/payment_records`, `b2b/payments`, `b2b/companies/payments`, `b2b/companies/credit`, `b2b/companies/payment_terms` | 33 | `internal/tools/b2b/` |
| [B2B sales staff and shopping lists](./components/b2b-sales.md) | `b2b/sales_staff`, `b2b/super_admins`, `b2b/companies/super_admins`, `b2b/shopping_lists` | 19 | `internal/tools/b2b/` |

369 tools in total, counting the gated `b2b` root.
<!-- generated:end -->

Every domain page has the same layout: files and tests, OAuth scope, limits and behaviour, then a generated table of tools with their handlers and arguments. In argument lists, `*` means required, `[]` an array and `{}` an object. `confirmed` applies to every R1–R3 tool and isn't repeated.

## Reading long files

The API reference and quirks files are lookups. Print only the section you need, for example price lists (6.6):

```bash
awk '/^### 6\.6 /{p=1} /^### 6\.7 /{p=0} p' docs/BC-API-Reference.md
```

## Keeping docs accurate

- **Tool tables are generated.** Run `make docs` after adding or changing a tool, and never edit between the `generated` markers.
- **`go test ./internal/server` checks the docs:** stale tables, tools without a page, tool paths that don't exist, broken links, and component pages over 28 KB.
- **Each fact lives in one place.** Limits and behaviour go on the component page. Policy goes in the development guide. BigCommerce behaviour goes in the reference or quirks file.
