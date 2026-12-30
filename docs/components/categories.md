# Categories

Category trees: create, update, move, reorder, delete, SEO audit, metafields, and assigning products to categories.

| | |
|---|---|
| **Handlers** | `internal/tools/catalog/categories*.go` |
| **Client** | `internal/bigcommerce/products.go` (category CRUD), `category_trees.go`, `metafields.go` (metafields and assignments) |
| **Tests** | `go test ./internal/tools/catalog` (`categories_*_test.go`) |
| **OAuth scope** | `store_v2_products` (`store_v2_products_read_only` for reads) |
| **API detail** | [Reference 6.2](../BC-API-Reference.md#62-catalog--categories); quirks: [trees vs legacy](../BC-API-SPECIFICITY.md#1-category-tree-vs-legacy-categories), [create is POST](../BC-API-SPECIFICITY.md#7-category-creation-post-not-put), [delete cascade](../BC-API-SPECIFICITY.md#8-category-deletion-cascade-behavior--product-impact), [metafields use the legacy path](../BC-API-SPECIFICITY.md#12-category-metafields-use-legacy-path-not-tree-path), [assignments](../BC-API-SPECIFICITY.md#13-dedicated-category-assignments-endpoints-mirror-the-catalog-side-pattern) |

## Where to look first

- **List, get, create, bulk update and both deletes:** `categories.go`.
- **Tree creation from one payload:** `categories_bulk_create.go`.
- **Name lookups:** `resolveParentName` in `categories.go`. More than one match is an error, never a guess.
- **Batch size:** `categoryBatchSize = 50` in `internal/bigcommerce/products.go`. It is a constant, not an env var.

## Limits and behaviour

| Tool | Notes |
|---|---|
| `catalog/categories/list` | Needs a filter or `list_all`. `channel_id` resolves to that storefront's tree |
| `catalog/categories/create` | Takes `parent_name` instead of an ID. Use `channel_id` or `tree_id` to create in a specific storefront's tree |
| `catalog/categories/bulk_create` | Up to 100 nodes and 8 levels in `categories_json`: nested `children`, or flat rows with `ref` and `parent_ref`. Creates level by level in chunks of 50. Builds a unique hierarchical `url.path` for each node (`url_path` overrides it). Duplicate sibling names and URL collisions are rejected before any POST. A failure part-way returns `partial_success` |
| `catalog/categories/move` | Checks for cycles and previews the affected subtree |
| `catalog/categories/reorder` | Give the sibling IDs in display order |
| `catalog/categories/delete`, `bulk_delete` | Three gates: child check, then `include_children=true` if there are children, then preview and confirm. Products are kept |
| `catalog/categories/metafields/set` | `permission_set` defaults to `write` |
| `catalog/products/assign_categories` | Only adds. Up to 100 products, 50 categories and 500 pairs |
| `catalog/products/unassign_categories` | Removes only the named product/category links. Up to 100 products and 50 categories. Prefer it to `catalog/products/update` with `categories`, which replaces the whole set |

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `catalog/categories/bulk_create` | R1 | Create a category tree in one call (level-by-level batch POST) | `handleBulkCreate` in `categories_bulk_create.go` |
| `catalog/categories/bulk_delete` | R3 | Bulk delete multiple categories from the store | `handleBulkDelete` in `categories.go` |
| `catalog/categories/bulk_update` | R1 | Bulk update category properties: visibility, SEO, name, sort order | `handleBulkUpdate` in `categories.go` |
| `catalog/categories/create` | R1 | Create a new category in the store's catalog | `handleCreate` in `categories.go` |
| `catalog/categories/delete` | R3 | Delete a single category from the store | `handleDelete` in `categories.go` |
| `catalog/categories/get` | R0 | Get a single category by ID with full details | `handleGet` in `categories.go` |
| `catalog/categories/list` | R0 | List or search categories by name, parent, visibility, or other filters | `handleList` in `categories.go` |
| `catalog/categories/metafields/delete` | R1 | Delete a metafield from a category | `handleMetafieldsDelete` in `categories_metafields.go` |
| `catalog/categories/metafields/list` | R0 | List metafields on a category | `handleMetafieldsList` in `categories_metafields.go` |
| `catalog/categories/metafields/set` | R1 | Create or update a metafield on a category | `handleMetafieldsSet` in `categories_metafields.go` |
| `catalog/categories/move` | R2 | Move a category to a new parent (reparent) | `handleMove` in `categories_move.go` |
| `catalog/categories/products` | R0 | List products belonging to a category | `handleCategoryProducts` in `categories_products.go` |
| `catalog/categories/reorder` | R1 | Reorder sibling categories by providing them in the desired order | `handleReorder` in `categories_reorder.go` |
| `catalog/categories/seo_audit` | R0 | Audit categories for missing SEO fields (page_title, meta_description, search_keywords) | `handleSEOAudit` in `categories_seo_audit.go` |
| `catalog/products/assign_categories` | R1 | Additively assign products to categories (no removal, no fetch needed) | `handleAssignCategories` in `categories_assignments.go` |
| `catalog/products/unassign_categories` | R2 | Remove products from specific categories (filter-based DELETE; non-destructive to other categories) | `handleUnassignCategories` in `categories_assignments.go` |

### Arguments

- `catalog/categories/bulk_create`: `categories_json*`, `channel_id`, `tree_id`
- `catalog/categories/bulk_delete`: `category_ids[]`, `include_children`
- `catalog/categories/bulk_update`: `category_ids[]`, `set_default_product_sort`, `set_description`, `set_is_visible`, `set_meta_description`, `set_name`, `set_page_title`, `set_search_keywords`, `set_sort_order`
- `catalog/categories/create`: `name*`, `channel_id`, `default_product_sort`, `description`, `is_visible`, `meta_description`, `page_title`, `parent_id`, `parent_name`, `search_keywords`, `sort_order`, `tree_id`
- `catalog/categories/delete`: `category_id`, `category_name`, `include_children`
- `catalog/categories/get`: `category_id*`
- `catalog/categories/list`: `channel_id`, `is_visible`, `keyword`, `list_all`, `name`, `name_like`, `parent_id`, `tree_id`
- `catalog/categories/metafields/delete`: `category_id`, `category_name`, `key`, `metafield_id`, `namespace`
- `catalog/categories/metafields/list`: `category_id`, `category_name`
- `catalog/categories/metafields/set`: `key*`, `namespace*`, `value*`, `category_id`, `category_name`, `description`, `permission_set`
- `catalog/categories/move`: `category_id`, `category_name`, `new_parent_id`, `new_parent_name`
- `catalog/categories/products`: `category_id`, `category_name`, `limit`, `sort`, `sort_direction`
- `catalog/categories/reorder`: `category_ids[]`, `category_names[]`, `increment`, `start_sort_order`
- `catalog/categories/seo_audit`: `parent_id`, `tree_id`
- `catalog/products/assign_categories`: `category_ids[]*`, `product_ids[]*`
- `catalog/products/unassign_categories`: `category_ids[]*`, `product_ids[]*`
<!-- generated:end -->
