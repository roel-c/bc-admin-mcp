# Carts and checkout

Server-side carts, their items and metafields, and the checkout steps that turn a cart into an order.

| | |
|---|---|
| **Handlers** | `internal/tools/carts/cart_tools.go`, `cart_metafields_tools.go`, `checkout_tools.go` |
| **Client** | `internal/bigcommerce/carts.go`, `checkouts.go` |
| **Tests** | `go test ./internal/tools/carts` |
| **OAuth scopes** | `store_cart` for `carts/cart`, `store_checkouts` for `carts/checkout` |
| **API detail** | [Reference 6.11](../BC-API-Reference.md#611-cart--checkout-rest-storefront) |

## Cart to order

The checkout ID is the cart UUID.

1. `carts/cart/create` with items, and `customer_id` and `channel_id` where they apply
2. `carts/checkout/billing_address`
3. `carts/checkout/consignment_add`: shipping address plus items
4. `carts/checkout/get`: read `available_shipping_options`
5. `carts/checkout/consignment_update` with a `shipping_option_id`
6. `carts/checkout/convert`: uses up the cart, and can't be undone
7. `orders/management/update_status`: the order starts as **Incomplete**, because convert takes no payment

## Limits and behaviour

| Tool | Notes |
|---|---|
| `carts/cart/create`, `carts/cart/items/add` | `line_items_json` and `custom_items_json`. Every quantity must be at least 1 |
| `carts/cart/checkout_url` | Returns cart, checkout and embedded-checkout URLs |
| `carts/cart/metafields/set` | Upserts by namespace + key. Defaults to `app_only` |
| `carts/checkout/billing_address` | Creates, or updates when `billing_address_id` is given. Needs `first_name`, `last_name`, `address1`, `city` and `country_code` |
| `carts/checkout/convert` | The preview warns when the billing address or a consignment is missing |

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `carts/cart/checkout_url` | R0 | Generate checkout and cart redirect URLs for a cart | `handleCheckoutURL` in `cart_tools.go` |
| `carts/cart/create` | R1 | Create a server-side cart with optional items and customer assignment | `handleCreate` in `cart_tools.go` |
| `carts/cart/delete` | R3 | Permanently delete a cart and all its contents | `handleDelete` in `cart_tools.go` |
| `carts/cart/get` | R0 | Get cart details by ID including line items and totals | `handleGet` in `cart_tools.go` |
| `carts/cart/items/add` | R1 | Add catalog or custom items to an existing cart | `handleItemsAdd` in `cart_tools.go` |
| `carts/cart/items/remove` | R2 | Remove a line item from a cart | `handleItemsRemove` in `cart_tools.go` |
| `carts/cart/items/update` | R1 | Update the quantity of a line item in a cart | `handleItemsUpdate` in `cart_tools.go` |
| `carts/cart/metafields/delete` | R1 | Delete a metafield from a cart by ID or namespace+key | `handleMetafieldDelete` in `cart_metafields_tools.go` |
| `carts/cart/metafields/list` | R0 | List all metafields on a cart | `handleMetafieldList` in `cart_metafields_tools.go` |
| `carts/cart/metafields/set` | R1 | Upsert a metafield on a cart by namespace+key (preview then confirm) | `handleMetafieldSet` in `cart_metafields_tools.go` |
| `carts/cart/update` | R1 | Update cart metadata (customer ID, channel, locale) | `handleUpdate` in `cart_tools.go` |
| `carts/checkout/billing_address` | R1 | Set or update the billing address on a checkout | `handleBillingAddress` in `checkout_tools.go` |
| `carts/checkout/consignment_add` | R1 | Add a shipping consignment (address + line items) to a checkout | `handleConsignmentAdd` in `checkout_tools.go` |
| `carts/checkout/consignment_update` | R1 | Update a consignment: select a shipping option or change address | `handleConsignmentUpdate` in `checkout_tools.go` |
| `carts/checkout/convert` | R2 | Convert a completed checkout into an order (irreversible) | `handleCheckoutConvert` in `checkout_tools.go` |
| `carts/checkout/coupon_apply` | R1 | Apply a coupon code to a checkout (preview then confirm) | `handleCouponApply` in `checkout_tools.go` |
| `carts/checkout/coupon_remove` | R2 | Remove an applied coupon code from a checkout | `handleCouponRemove` in `checkout_tools.go` |
| `carts/checkout/get` | R0 | Get checkout state: billing address, consignments, coupons, and totals | `handleCheckoutGet` in `checkout_tools.go` |

### Arguments

- `carts/cart/checkout_url`: `cart_id*`
- `carts/cart/create`: `channel_id`, `custom_items_json`, `customer_id`, `line_items_json`, `locale`
- `carts/cart/delete`: `cart_id*`
- `carts/cart/get`: `cart_id*`, `include_redirect_urls`
- `carts/cart/items/add`: `cart_id*`, `custom_items_json`, `line_items_json`
- `carts/cart/items/remove`: `cart_id*`, `item_id*`
- `carts/cart/items/update`: `cart_id*`, `item_id*`, `quantity*`, `custom_item_list_price`, `custom_item_name`, `custom_item_sku`, `product_id`, `variant_id`
- `carts/cart/metafields/delete`: `cart_id*`, `key`, `metafield_id`, `namespace`
- `carts/cart/metafields/list`: `cart_id*`
- `carts/cart/metafields/set`: `cart_id*`, `key*`, `namespace*`, `value*`, `description`, `permission_set`
- `carts/cart/update`: `cart_id*`, `channel_id`, `customer_id`, `locale`
- `carts/checkout/billing_address`: `address_json*`, `checkout_id*`, `billing_address_id`
- `carts/checkout/consignment_add`: `address_json*`, `checkout_id*`, `line_items_json*`
- `carts/checkout/consignment_update`: `checkout_id*`, `consignment_id*`, `address_json`, `line_items_json`, `shipping_option_id`
- `carts/checkout/convert`: `checkout_id*`
- `carts/checkout/coupon_apply`: `checkout_id*`, `coupon_code*`
- `carts/checkout/coupon_remove`: `checkout_id*`, `coupon_code*`
- `carts/checkout/get`: `checkout_id*`
<!-- generated:end -->
