# Brands

Brand records, brand images and brand metafields.

| | |
|---|---|
| **Handlers** | `internal/tools/catalog/brands.go`, `brands_metafields.go` |
| **Client** | `internal/bigcommerce/brands.go`, `metafields.go` |
| **Tests** | `go test ./internal/tools/catalog` (`brands_test.go`, `brands_metafields_test.go`) |
| **OAuth scope** | `store_v2_products` (`store_v2_products_read_only` for reads) |
| **API detail** | [Reference 6.3](../BC-API-Reference.md#63-catalog--brands) |

## Limits and behaviour

| Tool | Notes |
|---|---|
| `catalog/brands/list` | Needs a filter or `list_all` |
| `catalog/brands/delete` | Products are kept, and their brand link is cleared |
| `catalog/brands/image/set` | BigCommerce fetches a public `image_url`. File upload is not supported |
| `catalog/brands/metafields/*` | Find the brand by `brand_id` or exact `brand_name`. `permission_set` defaults to `write` |

Metafield logic is shared with products and categories in `metafield_shared.go`.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `catalog/brands/create` | R1 | Create a new catalog brand | `handleCreate` in `brands.go` |
| `catalog/brands/delete` | R3 | Permanently delete a brand by ID | `handleDelete` in `brands.go` |
| `catalog/brands/get` | R0 | Get a single brand by ID | `handleGet` in `brands.go` |
| `catalog/brands/image/delete` | R2 | Remove a brand's image | `handleImageDelete` in `brands.go` |
| `catalog/brands/image/set` | R1 | Set or replace a brand's image by URL | `handleImageSet` in `brands.go` |
| `catalog/brands/list` | R0 | List or search brands by name, keyword, page title, or ID | `handleList` in `brands.go` |
| `catalog/brands/metafields/delete` | R1 | Delete a metafield from a brand | `handleBrandMetafieldsDelete` in `brands_metafields.go` |
| `catalog/brands/metafields/list` | R0 | List metafields on a brand | `handleBrandMetafieldsList` in `brands_metafields.go` |
| `catalog/brands/metafields/set` | R1 | Create or update a metafield on a brand | `handleBrandMetafieldsSet` in `brands_metafields.go` |
| `catalog/brands/update` | R1 | Update an existing brand | `handleUpdate` in `brands.go` |

### Arguments

- `catalog/brands/create`: `name*`, `custom_url`, `image_url`, `layout_file`, `meta_description`, `page_title`, `search_keywords`
- `catalog/brands/delete`: `brand_id*`
- `catalog/brands/get`: `brand_id*`
- `catalog/brands/image/delete`: `brand_id*`
- `catalog/brands/image/set`: `brand_id*`, `image_url*`
- `catalog/brands/list`: `id`, `keyword`, `list_all`, `name`, `name_like`, `page_title`, `page_title_like`, `sort`, `sort_direction`
- `catalog/brands/metafields/delete`: `brand_id`, `brand_name`, `key`, `metafield_id`, `namespace`
- `catalog/brands/metafields/list`: `brand_id`, `brand_name`
- `catalog/brands/metafields/set`: `key*`, `namespace*`, `value*`, `brand_id`, `brand_name`, `description`, `permission_set`
- `catalog/brands/update`: `brand_id*`, `custom_url`, `image_url`, `layout_file`, `meta_description`, `name`, `page_title`, `search_keywords`
<!-- generated:end -->
