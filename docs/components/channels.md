# Channels and MSF

Sales channels, their category trees and product listings, and which products belong to which channel. For the wider multi-storefront picture, see the [MSF guide](../MSF.md).

| | |
|---|---|
| **Handlers** | `internal/tools/catalog/channel_tools.go`, `channel_listings_tools.go`, `products_channel_assignments.go`, `products_channel_summary.go` |
| **Client** | `internal/bigcommerce/channels.go`, `channel_listings.go`, `channel_assignments.go`, `category_trees.go` |
| **Tests** | `go test ./internal/tools/catalog` (`channel_tools_test.go`, `products_channel_*_test.go`); live: `make smoke-msf` |
| **OAuth scopes** | Channels: `store_channel_settings`. Listings: `store_channel_listings`. Assignments and trees: `store_v2_products`. Reads accept the `_read_only` form of each |
| **API detail** | [Reference 6.12](../BC-API-Reference.md#612-channels--multi-storefront-msf) |

## Assignments vs listings

BigCommerce separates **which channels may sell a product** from **how it appears there**. Mixing them up is the usual cause of "assigned but not visible".

| | Assignment | Listing |
|---|---|---|
| Tools | `catalog/products/channel_assignments/*` | `catalog/channels/listings/*` |
| REST | `/v3/catalog/products/channel-assignments` | `/v3/channels/{channel_id}/listings` |
| Controls | Whether the product is in the channel's sellable catalog at all | State, and name or description overrides, on that channel |
| Use it when | "Make this SKU available on the AU storefront" | "It's assigned but doesn't show", or you need channel-specific copy |

`catalog/products/channel_summary` reads both for a few products, so start there when diagnosing visibility.

Listing states: `active`, `disabled`, `error`, `pending`, `pending_disable`, `pending_delete`, `partially_rejected`, `queued`, `rejected`, `submitted`, `deleted`. Variant listings use the same set without `partially_rejected`. Unknown states are rejected before the API call.

## Limits and behaviour

| Tool | Notes |
|---|---|
| `catalog/channels/list` | `active_only` keeps storefront channels that are `active` or `prelaunch`. Returns `multi_storefront_likely` |
| `catalog/channels/update` | Needs `name` or `status` (`active`, `inactive`, `connected`, `disconnected`, `prelaunch`). Deleted and terminated channels return 422 |
| `catalog/channels/listings/list` | Fetches up to 2,000 rows per call. The `product_ids` filter takes up to 50 |
| `catalog/channels/listings/create`, `update` | `listings_json` up to 10 listings and 256 KiB. Create needs `variants` on every row, and update needs `listing_id` |
| `catalog/products/channel_assignments/list` | Needs `product_ids` (up to 100) or `channel_ids` (up to 20) |
| `catalog/products/channel_assignments/assign` | Every product × every channel, up to 500 pairs. Only adds |
| `catalog/products/channel_assignments/remove` | `product_ids` required (up to 100), `channel_ids` optional (up to 20) |
| `catalog/products/channel_summary` | Up to 5 products and 25 channels |

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `catalog/channels/category_trees` | R0 | List category trees for MSF (optional filter by channel_id) | `handleCategoryTrees` in `channel_tools.go` |
| `catalog/channels/get` | R0 | Get a single sales channel by ID | `handleGet` in `channel_tools.go` |
| `catalog/channels/list` | R0 | List sales channels for the connected BigCommerce store (MSF / routing context) | `handleList` in `channel_tools.go` |
| `catalog/channels/listings/create` | R1 | Create channel listings (POST) | `handleListingsCreate` in `channel_listings_tools.go` |
| `catalog/channels/listings/list` | R0 | List channel product listings (MSF / marketplaces / POS) | `handleListingsList` in `channel_listings_tools.go` |
| `catalog/channels/listings/update` | R2 | Update channel listings (PUT) | `handleListingsUpdate` in `channel_listings_tools.go` |
| `catalog/channels/update` | R2 | Update a channel's name or status (preview → confirm) | `handleUpdate` in `channel_tools.go` |
| `catalog/products/channel_assignments/assign` | R1 | Assign products to channels (additive PUT) | `handleAssignChannels` in `products_channel_assignments.go` |
| `catalog/products/channel_assignments/list` | R0 | List product ↔ channel assignments (MSF) | `handleListChannelAssignments` in `products_channel_assignments.go` |
| `catalog/products/channel_assignments/remove` | R2 | Remove product ↔ channel assignments (DELETE) | `handleRemoveChannelAssignments` in `products_channel_assignments.go` |
| `catalog/products/channel_summary` | R0 | Per-product MSF snapshot: assignments + listing state across channels | `handleChannelSummary` in `products_channel_summary.go` |

### Arguments

- `catalog/channels/category_trees`: `channel_id`
- `catalog/channels/get`: `channel_id*`
- `catalog/channels/list`: `active_only`, `status`, `type`
- `catalog/channels/listings/create`: `channel_id*`, `listings_json*`
- `catalog/channels/listings/list`: `channel_id*`, `product_ids[]`
- `catalog/channels/listings/update`: `channel_id*`, `listings_json*`
- `catalog/channels/update`: `channel_id*`, `name`, `status`
- `catalog/products/channel_assignments/assign`: `channel_ids[]*`, `product_ids[]*`
- `catalog/products/channel_assignments/list`: `channel_ids[]`, `product_ids[]`
- `catalog/products/channel_assignments/remove`: `product_ids[]*`, `channel_ids[]`
- `catalog/products/channel_summary`: `product_ids[]*`, `include_unassigned_channels`
<!-- generated:end -->
