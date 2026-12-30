# Inventory

Locations, stock at each location, backorder limits, and absolute or relative stock adjustments.

| | |
|---|---|
| **Handlers** | `internal/tools/inventory/tools.go`, `backorder_messages.go` |
| **Client** | `internal/bigcommerce/inventory.go` |
| **Tests** | `go test ./internal/tools/inventory`, `go test ./internal/bigcommerce -run Inventory` |
| **OAuth scope** | `store_inventory` |
| **API detail** | [Reference 6.13](../BC-API-Reference.md#613-inventory--locations); quirks: [backorders vs preorder](../BC-API-SPECIFICITY.md#15-inventory-backorders-vs-catalog-preorder) |

## Which write to use

| Goal | Tool |
|---|---|
| Set stock to a number | `inventory/adjustments/absolute` |
| Add or remove stock | `inventory/adjustments/relative` |
| Set `backorder_limit` or safety stock at a location | `inventory/locations/items/update` |
| Other item fields across locations | `inventory/items/update_batch` (**not** `backorder_limit`) |

## Limits and behaviour

- **Batch writes take up to 10 rows** (`BC_INVENTORY_BATCH_SIZE`).
- **Row identity** for adjustments and location settings is exactly one of `variant_id`, `product_id` or `sku`.
- Adjustments take `quantity`, `qty_backordered` or both. Absolute values must be ≥ 0. A relative row needs at least one non-zero delta.
- `inventory/items/update_batch` takes an `update` object holding `items[]` or `data[]`.
- `inventory/items/list` needs a filter or `list_all=true`. `inventory/items/get` reads one variant.
- BigCommerce repeats the backorder message on every row. The read tools list each message once in `backorder_messages`, and rows refer to it by `settings.backorder_message_id`.
- `inventory/locations/create` needs `managed_by_external_source`, `time_zone`, `address.email` and `address.geo_coordinates`.
- New location metafields default to `app_only`.
- Adjustments can't be deleted, only reversed with another adjustment.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `inventory/adjustments/absolute` | R2 | Submit absolute inventory adjustment batch (V3) | `handleAbsoluteAdjustment` in `tools.go` |
| `inventory/adjustments/relative` | R2 | Submit relative inventory adjustment batch (V3) | `handleRelativeAdjustment` in `tools.go` |
| `inventory/items/get` | R0 | Get one variant inventory record (V3) | `handleGetItem` in `tools.go` |
| `inventory/items/list` | R0 | List inventory items with optional filters (V3) | `handleListItems` in `tools.go` |
| `inventory/items/update_batch` | R2 | Batch update inventory items settings (V3) | `handleUpdateItemsBatch` in `tools.go` |
| `inventory/locations/create` | R2 | Create inventory location (V3) | `handleCreateLocation` in `tools.go` |
| `inventory/locations/delete` | R3 | Delete inventory location (V3) | `handleDeleteLocation` in `tools.go` |
| `inventory/locations/items/list` | R0 | List inventory items at one location (V3) | `handleListLocationItems` in `tools.go` |
| `inventory/locations/items/update` | R2 | Update inventory settings at one location (V3) | `handleUpdateLocationItems` in `tools.go` |
| `inventory/locations/list` | R0 | List inventory locations (V3) | `handleListLocations` in `tools.go` |
| `inventory/locations/metafields/delete` | R1 | Delete one inventory location metafield (V3) | `handleDeleteLocationMetafield` in `tools.go` |
| `inventory/locations/metafields/list` | R0 | List metafields on one inventory location (V3) | `handleListLocationMetafields` in `tools.go` |
| `inventory/locations/metafields/set` | R1 | Create or update one inventory location metafield (upsert by namespace+key) | `handleSetLocationMetafield` in `tools.go` |
| `inventory/locations/update` | R2 | Update inventory location (V3) | `handleUpdateLocation` in `tools.go` |

### Arguments

- `inventory/adjustments/absolute`: `items[]*`, `reason*`
- `inventory/adjustments/relative`: `items[]*`, `reason*`
- `inventory/items/get`: `variant_id*`
- `inventory/items/list`: `limit`, `list_all`, `location_ids[]`, `page`, `product_ids[]`, `skus[]`, `variant_ids[]`
- `inventory/items/update_batch`: `update{}*`
- `inventory/locations/create`: `location{}*`
- `inventory/locations/delete`: `location_id*`
- `inventory/locations/items/list`: `location_id*`, `limit`, `page`, `product_ids[]`, `skus[]`, `variant_ids[]`
- `inventory/locations/items/update`: `location_id*`, `settings[]*`
- `inventory/locations/list`: `limit`, `page`
- `inventory/locations/metafields/delete`: `location_id*`, `key`, `metafield_id`, `namespace`
- `inventory/locations/metafields/list`: `location_id*`, `limit`, `page`
- `inventory/locations/metafields/set`: `key*`, `location_id*`, `namespace*`, `value*`, `description`, `permission_set`
- `inventory/locations/update`: `location_id*`, `patch{}*`
<!-- generated:end -->
