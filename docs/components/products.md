# Products and variants

Product records and everything attached to one product: images, options, variants, modifiers, custom fields and metafields. Also the global variant list and batch update.

| | |
|---|---|
| **Handlers** | `internal/tools/catalog/products*.go`, `variants_global.go` |
| **Client** | `internal/bigcommerce/products.go`, `product_*.go`, `variants_catalog.go`, `metafields.go` |
| **Shared helpers** | `product_resolve.go` (find by ID, exact SKU or exact name), `variant_option_resolve.go`, `variant_update_parse.go`, `metafield_shared.go`, `image_url_probe.go` |
| **Tests** | `go test ./internal/tools/catalog` (`products_*_test.go`, `variants_global_test.go`) |
| **OAuth scope** | `store_v2_products` (`store_v2_products_read_only` for reads) |
| **API detail** | [Reference 6.1, 6.4, 6.5](../BC-API-Reference.md#61-catalog--products); quirks: [variant price 0](../BC-API-SPECIFICITY.md#2-variant-price-inheritance-price-0), [calculated_price](../BC-API-SPECIFICITY.md#4-product-price-vs-calculated_price), [filters](../BC-API-SPECIFICITY.md#5-query-parameter-filter-operators) |

Category assignment is on the [Categories](./categories.md) page. Channel assignment is on [Channels and MSF](./channels.md).

## Where to look first

- **Search, get, and all core product registrations:** `products.go`. Search filters are the declarative `ProductSearchFilters` table. A new filter needs one table entry and one `mcp.With*` schema line.
- **Update:** `products_update.go`. `fieldExtractor` reads typed fields. `UpdateParams.cacheKey` is a SHA-256 of the targeting, fields and `channel_ids`, so a confirm whose arguments differ from the preview never reuses its cached products.
- **Product and variant metafields:** both go through `metafieldUpsertExecute` in `metafield_shared.go`, which brands and categories also use. Bulk deletes resolve IDs with `metafieldResolveIDByNamespaceKey`.

## Limits and behaviour

| Tool | Notes |
|---|---|
| `catalog/products/search` | `channel_ids` maps to `channel_id:in` for multi-storefront stores |
| `catalog/products/get` | Returns `variant_count` and `has_variant_pricing`. Pass `include_variants=true` for the variant array |
| `catalog/products/create` | Inline `images` URLs are probed (HEAD, then GET, about 3 s) before the preview, and a non-2xx fails fast. Inline `variants` create the product and its variants in one call. `channel_ids` adds channel assignments after the create |
| `catalog/products/update` | Target by exactly one of `product_ids`, `sku`, `product_name` or `category_id`. **Every targeted product gets the same field values**: there is no percentage or per-product price change. `categories` replaces the whole set. `channel_ids` only adds, up to 500 product × channel pairs |
| `catalog/products/bulk_sku_update` | Two same-length arrays, `product_ids` and `skus`, up to 100 pairs. Use it when each product needs a different SKU |
| `catalog/products/delete` | Permanent. Needs a preview with the same targeting first, otherwise it returns "no matching preview found". Prefer `is_visible: false` |
| `catalog/products/options/delete` | Also removes the variants that depend on the option |
| `catalog/products/variants/create` | `option_values` accept `option_display_name` + `label`, resolved to IDs with one options lookup, or IDs directly |
| `catalog/products/variants/create_batch` | Up to 50 variants on one product: one options lookup, then sequential creates. Mixed results return `partial_success` |
| `catalog/products/custom_fields/create` | Always creates, so it can add a second field with the same name. Use `set` to upsert by name |
| `catalog/products/custom_fields/bulk_set` | Up to 20 `{name, value}` rows in `fields_json` on one product, written sequentially |
| `catalog/products/metafields/set` | `permission_set` defaults to `app_only`. Use `read_and_sf_access` or `write_and_sf_access` for values the storefront must read |
| `catalog/products/metafields/bulk_set`, `bulk_delete` | Up to 50 products, sequential. Delete skips products without the metafield |
| `catalog/products/variants/metafields/bulk_set`, `bulk_delete` | One product, up to 50 variants, chosen by `variant_ids` or `variant_sku_contains` (case-insensitive) |
| `catalog/products/variants/metafields/bulk_set_products`, `bulk_delete_products` | Up to 50 products and 500 variant writes. `variant_scope` is `all_variants`, `first_variant_only` or `sku_contains` |
| `catalog/variants/list` | One page per call, even with `list_all`: `limit` 50 by default, 250 at most. Up to 100 `product_ids` or `variant_ids`. Returns `total`, `has_more` and `next_page` |
| `catalog/variants/bulk_update` | Up to 200 rows, sent in chunks of `BC_VARIANT_BATCH_SIZE` (10). Each row needs `variant_id` and at least one field |

Price fields are **not range-checked** by this server: a wrong price is only caught in the preview or by BigCommerce.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `catalog/products/bulk_sku_update` | R1 | Batch-update the SKU of multiple specific products in one call (one product_id → one new SKU per entry, up to 100 pairs) | `handleBulkSKUUpdate` in `products_bulk_update_sku.go` |
| `catalog/products/create` | R1 | Create a new product with all available fields, optional images, and category assignments | `handleCreate` in `products_create.go` |
| `catalog/products/custom_fields/bulk_set` | R1 | Upsert multiple custom fields on one product in a single call | `handleCustomFieldBulkSet` in `products_custom_fields.go` |
| `catalog/products/custom_fields/create` | R1 | Always create a new custom field on a product (no upsert) | `handleCustomFieldCreate` in `products_custom_fields.go` |
| `catalog/products/custom_fields/delete` | R2 | Delete a custom field from a product | `handleCustomFieldDelete` in `products_custom_fields.go` |
| `catalog/products/custom_fields/list` | R0 | List all custom fields for a product | `handleCustomFieldList` in `products_custom_fields.go` |
| `catalog/products/custom_fields/set` | R1 | Create or update a custom field on a product (upsert) | `handleCustomFieldSet` in `products_custom_fields.go` |
| `catalog/products/delete` | R3 | Permanently delete one or more products (DESTRUCTIVE — cannot be undone) | `handleDelete` in `products_delete.go` |
| `catalog/products/get` | R0 | Get product details by ID; pass include_variants=true for full variant list | `handleGet` in `products.go` |
| `catalog/products/images/add` | R1 | Add an image to a product by URL (JPEG, PNG, GIF, WebP) | `handleImageAdd` in `products_images.go` |
| `catalog/products/images/delete` | R2 | Delete a product image | `handleImageDelete` in `products_images.go` |
| `catalog/products/images/list` | R0 | List all images for a product | `handleImageList` in `products_images.go` |
| `catalog/products/metafields/bulk_delete` | R1 | Delete a metafield (namespace+key) from many products | `handleProductMetafieldsBulkDelete` in `products_metafields_bulk.go` |
| `catalog/products/metafields/bulk_set` | R1 | Set the same metafield (namespace+key+value) on many products | `handleProductMetafieldsBulkSet` in `products_metafields_bulk.go` |
| `catalog/products/metafields/delete` | R1 | Delete a product metafield | `handleProductMetafieldsDelete` in `products_metafields.go` |
| `catalog/products/metafields/list` | R0 | List all metafields on a product | `handleProductMetafieldsList` in `products_metafields.go` |
| `catalog/products/metafields/set` | R1 | Create or update a product metafield (upsert by namespace+key) | `handleProductMetafieldsSet` in `products_metafields.go` |
| `catalog/products/modifiers/create` | R1 | Create a modifier on a product | `handleModifierCreate` in `products_modifiers.go` |
| `catalog/products/modifiers/delete` | R2 | Delete a modifier from a product | `handleModifierDelete` in `products_modifiers.go` |
| `catalog/products/modifiers/list` | R0 | List all modifiers for a product | `handleModifierList` in `products_modifiers.go` |
| `catalog/products/options/create` | R1 | Create a variant-generating option on a product | `handleOptionCreate` in `products_options.go` |
| `catalog/products/options/delete` | R2 | Delete a product option (removes associated variants) | `handleOptionDelete` in `products_options.go` |
| `catalog/products/options/list` | R0 | List all variant-generating options for a product | `handleOptionList` in `products_options.go` |
| `catalog/products/options/update` | R1 | Update an existing product option | `handleOptionUpdate` in `products_options.go` |
| `catalog/products/search` | R0 | Search products by category, name, SKU, price, or other filters | `handleSearch` in `products.go` |
| `catalog/products/update` | R1 | Update any writable field on one or more products (pricing, SEO, visibility, inventory, shipping, dimensions, identifiers, Open Graph, and more) | `handleUpdate` in `products_update.go` |
| `catalog/products/variants/create` | R1 | Create a new variant on a product | `handleVariantCreate` in `products_variants.go` |
| `catalog/products/variants/create_batch` | R1 | Create multiple variants on one product in a single preview→confirm | `handleVariantCreateBatch` in `products_variants.go` |
| `catalog/products/variants/delete` | R2 | Delete a product variant | `handleVariantDelete` in `products_variants.go` |
| `catalog/products/variants/list` | R0 | List all variants for a product with full field details | `handleVariantList` in `products_variants.go` |
| `catalog/products/variants/metafields/bulk_delete` | R1 | Delete a metafield (namespace+key) from many variants of one product | `handleVariantMetafieldsBulkDelete` in `products_variants_metafields_bulk.go` |
| `catalog/products/variants/metafields/bulk_delete_products` | R1 | Delete a variant metafield (namespace+key) across many variants on many products | `handleVariantMetafieldsBulkDeleteProducts` in `products_variants_metafields_bulk.go` |
| `catalog/products/variants/metafields/bulk_set` | R1 | Set the same metafield (namespace+key+value) on many variants of one product | `handleVariantMetafieldsBulkSet` in `products_variants_metafields_bulk.go` |
| `catalog/products/variants/metafields/bulk_set_products` | R1 | Set the same variant metafield on many variants across many products | `handleVariantMetafieldsBulkSetProducts` in `products_variants_metafields_bulk.go` |
| `catalog/products/variants/metafields/delete` | R1 | Delete a variant metafield | `handleVariantMetafieldsDelete` in `products_variants_metafields.go` |
| `catalog/products/variants/metafields/list` | R0 | List all metafields on a product variant | `handleVariantMetafieldsList` in `products_variants_metafields.go` |
| `catalog/products/variants/metafields/set` | R1 | Create or update a variant metafield (upsert by namespace+key) | `handleVariantMetafieldsSet` in `products_variants_metafields.go` |
| `catalog/products/variants/update` | R1 | Update a single variant's fields | `handleVariantUpdate` in `products_variants.go` |
| `catalog/variants/bulk_update` | R2 | Batch update variants via PUT /v3/catalog/variants (IMS-style bulk) | `handleGlobalBulkUpdate` in `variants_global.go` |
| `catalog/variants/list` | R0 | List or search variants via global catalog API (GET /v3/catalog/variants) | `handleGlobalList` in `variants_global.go` |

### Arguments

- `catalog/products/bulk_sku_update`: `product_ids[]`, `skus[]`
- `catalog/products/create`: `name*`, `availability`, `availability_description`, `bin_picking_number`, `brand_id`, `category_ids[]`, `channel_ids[]`, `condition`, `cost_price`, `depth`, `description`, `fixed_cost_shipping_price`, `gift_wrapping_options_list[]`, `gift_wrapping_options_type`, `gtin`, `height`, `images[]`, `inventory_level`, `inventory_tracking`, `inventory_warning_level`, `is_condition_shown`, `is_featured`, `is_free_shipping`, `is_preorder_only`, `is_visible`, `layout_file`, `map_price`, `meta_description`, `mpn`, `open_graph_description`, `open_graph_title`, `open_graph_type`, `open_graph_use_image`, `open_graph_use_meta_description`, `open_graph_use_product_name`, `order_quantity_maximum`, `order_quantity_minimum`, `page_title`, `preorder_message`, `preorder_release_date`, `price`, `related_products[]`, `retail_price`, `sale_price`, `search_keywords`, `sku`, `sort_order`, `tax_class_id`, `type`, `upc`, `variants[]`, `warranty`, `weight`, `width`
- `catalog/products/custom_fields/bulk_set`: `fields_json*`, `product_id*`
- `catalog/products/custom_fields/create`: `name*`, `product_id*`, `value*`
- `catalog/products/custom_fields/delete`: `product_id*`, `custom_field_id`, `name`
- `catalog/products/custom_fields/list`: `product_id*`
- `catalog/products/custom_fields/set`: `name*`, `product_id*`, `value*`
- `catalog/products/delete`: `product_ids[]`, `product_name`, `sku`
- `catalog/products/get`: `product_id*`, `include_variants`
- `catalog/products/images/add`: `image_url*`, `product_id*`, `description`, `is_thumbnail`, `sort_order`
- `catalog/products/images/delete`: `image_id*`, `product_id*`
- `catalog/products/images/list`: `product_id*`
- `catalog/products/metafields/bulk_delete`: `key*`, `namespace*`, `product_ids[]*`
- `catalog/products/metafields/bulk_set`: `key*`, `namespace*`, `product_ids[]*`, `value*`, `description`, `permission_set`
- `catalog/products/metafields/delete`: `key`, `metafield_id`, `namespace`, `product_id`, `product_name`, `sku`
- `catalog/products/metafields/list`: `product_id`, `product_name`, `sku`
- `catalog/products/metafields/set`: `key*`, `namespace*`, `value*`, `description`, `permission_set`, `product_id`, `product_name`, `sku`
- `catalog/products/modifiers/create`: `display_name*`, `product_id*`, `type*`, `option_values[]`, `required`, `sort_order`
- `catalog/products/modifiers/delete`: `modifier_id*`, `product_id*`
- `catalog/products/modifiers/list`: `product_id*`
- `catalog/products/options/create`: `display_name*`, `product_id*`, `type*`, `option_values[]`, `sort_order`
- `catalog/products/options/delete`: `option_id*`, `product_id*`
- `catalog/products/options/list`: `product_id*`
- `catalog/products/options/update`: `option_id*`, `product_id*`, `display_name`, `option_values[]`, `sort_order`
- `catalog/products/search`: `brand_id`, `category_id`, `channel_ids[]`, `include_fields`, `is_visible`, `keyword`, `name`, `name_like`, `price_max`, `price_min`, `sku`, `sku_like`, `sort`, `sort_direction`
- `catalog/products/update`: `availability`, `availability_description`, `bin_picking_number`, `brand_id`, `categories[]`, `category_id`, `channel_ids[]`, `condition`, `cost_price`, `custom_url`, `depth`, `description`, `fixed_cost_shipping_price`, `gift_wrapping_options_list[]`, `gift_wrapping_options_type`, `gtin`, `height`, `inventory_level`, `inventory_tracking`, `inventory_warning_level`, `is_condition_shown`, `is_featured`, `is_free_shipping`, `is_preorder_only`, `is_visible`, `layout_file`, `limit`, `map_price`, `meta_description`, `mpn`, `name`, `open_graph_description`, `open_graph_title`, `open_graph_type`, `open_graph_use_image`, `open_graph_use_meta_description`, `open_graph_use_product_name`, `order_quantity_maximum`, `order_quantity_minimum`, `page_title`, `preorder_message`, `preorder_release_date`, `price`, `product_ids[]`, `product_name`, `related_products[]`, `retail_price`, `sale_price`, `search_keywords`, `sku`, `sku_field`, `sort`, `sort_direction`, `sort_order`, `tax_class_id`, `type`, `upc`, `warranty`, `weight`, `width`
- `catalog/products/variants/create`: `product_id*`, `bin_picking_number`, `cost_price`, `depth`, `gtin`, `height`, `image_url`, `inventory_level`, `inventory_warning_level`, `map_price`, `mpn`, `option_values[]`, `price`, `purchasing_disabled`, `purchasing_disabled_message`, `retail_price`, `sale_price`, `sku`, `upc`, `weight`, `width`
- `catalog/products/variants/create_batch`: `product_id*`, `variants[]*`
- `catalog/products/variants/delete`: `product_id*`, `variant_id*`
- `catalog/products/variants/list`: `product_id*`
- `catalog/products/variants/metafields/bulk_delete`: `key*`, `namespace*`, `product_id`, `product_name`, `sku`, `variant_ids[]`, `variant_sku_contains`
- `catalog/products/variants/metafields/bulk_delete_products`: `key*`, `namespace*`, `product_ids[]*`, `variant_scope*`, `variant_sku_contains`
- `catalog/products/variants/metafields/bulk_set`: `key*`, `namespace*`, `value*`, `description`, `permission_set`, `product_id`, `product_name`, `sku`, `variant_ids[]`, `variant_sku_contains`
- `catalog/products/variants/metafields/bulk_set_products`: `key*`, `namespace*`, `product_ids[]*`, `value*`, `variant_scope*`, `description`, `permission_set`, `variant_sku_contains`
- `catalog/products/variants/metafields/delete`: `key`, `metafield_id`, `namespace`, `product_id`, `product_name`, `sku`, `variant_id`, `variant_sku`
- `catalog/products/variants/metafields/list`: `product_id`, `product_name`, `sku`, `variant_id`, `variant_sku`
- `catalog/products/variants/metafields/set`: `key*`, `namespace*`, `value*`, `description`, `permission_set`, `product_id`, `product_name`, `sku`, `variant_id`, `variant_sku`
- `catalog/products/variants/update`: `product_id*`, `variant_id*`, `bin_picking_number`, `cost_price`, `depth`, `gtin`, `height`, `image_url`, `inventory_level`, `inventory_warning_level`, `map_price`, `mpn`, `price`, `purchasing_disabled`, `purchasing_disabled_message`, `retail_price`, `sale_price`, `sku`, `upc`, `weight`, `width`
- `catalog/variants/bulk_update`: `updates[]`
- `catalog/variants/list`: `limit`, `list_all`, `page`, `product_id`, `product_ids[]`, `sku`, `sku_like`, `sort`, `sort_direction`, `variant_id`, `variant_ids[]`
<!-- generated:end -->
