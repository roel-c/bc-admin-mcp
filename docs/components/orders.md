# Orders

Order records and their sub-resources, shipments, payment actions and refunds. Orders are mostly V2 API. Payment actions, refunds, transactions and metafields are V3.

| | |
|---|---|
| **Handlers** | `internal/tools/orders/management_tools.go`, `subresources_tools.go`, `metafields_tools.go`, `shipments_tools.go`, `payment_actions_tools.go` (payments and refunds) |
| **Client** | `internal/bigcommerce/orders.go` |
| **Tests** | `go test ./internal/tools/orders`, `go test ./internal/bigcommerce -run Order` |
| **OAuth scopes** | `store_v2_orders`. Payment actions and transactions also accept `store_v2_transactions` |
| **API detail** | [Reference 6.7](../BC-API-Reference.md#67-orders), [6.8](../BC-API-Reference.md#68-order-shipments), [6.17](../BC-API-Reference.md#617-payments) |

## Limits and behaviour

| Tool | Notes |
|---|---|
| `orders/management/list` | One page with `page`/`limit`, or every page with `list_all=true` |
| `orders/management/get` | Also fetches the line items |
| `orders/management/create` | Passes your order payload to `POST /v2/orders` |
| `orders/management/update` | The preview warns that edits can affect promotions and discounts |
| `orders/management/update_status` | Sends `status_id` only. Use it to move orders created by `carts/checkout/convert` out of Incomplete |
| `orders/management/delete` | Re-read the order afterwards. On at least one live store it reported `deleted` while the order still existed |
| `orders/management/metafields/set` | New metafields default to `app_only` |
| `orders/fulfillment/shipments/create` | Needs `order_address_id` (from `orders/management/shipping_addresses/list`) and `items` (up to 250) |
| `orders/payments/capture`, `orders/payments/void`, `orders/refunds/create` | R3: one order at a time, each with its own confirmation |
| `orders/refunds/quote` | Run it before `orders/refunds/create` to avoid 422s |

Order metadata for B2B Edition (company, PO number) is on [B2B quotes and orders](./b2b-quotes-orders.md).

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `orders/fulfillment/shipments/create` | R1 | Create an order shipment (V2) | `handleCreateShipment` in `shipments_tools.go` |
| `orders/fulfillment/shipments/delete` | R3 | Delete one shipment on an order (V2) | `handleDeleteShipment` in `shipments_tools.go` |
| `orders/fulfillment/shipments/get` | R0 | Get one shipment on an order (V2) | `handleGetShipment` in `shipments_tools.go` |
| `orders/fulfillment/shipments/list` | R0 | List shipments for one order (V2) | `handleListShipments` in `shipments_tools.go` |
| `orders/fulfillment/shipments/update` | R1 | Update one shipment on an order (V2) | `handleUpdateShipment` in `shipments_tools.go` |
| `orders/management/count` | R0 | Count orders with filters (V2) | `handleCount` in `management_tools.go` |
| `orders/management/coupons/list` | R0 | List coupons for one order (V2) | `handleListCoupons` in `subresources_tools.go` |
| `orders/management/create` | R2 | Create one manual order (V2) | `handleCreate` in `management_tools.go` |
| `orders/management/delete` | R3 | Delete one order (V2) | `handleDelete` in `management_tools.go` |
| `orders/management/get` | R0 | Get order details and line items (V2) | `handleGet` in `management_tools.go` |
| `orders/management/list` | R0 | List/search orders (V2) | `handleList` in `management_tools.go` |
| `orders/management/messages/list` | R0 | List messages for one order (V2) | `handleListMessages` in `subresources_tools.go` |
| `orders/management/metafields/delete` | R1 | Delete one order metafield (V3) | `handleDelete` in `metafields_tools.go` |
| `orders/management/metafields/list` | R0 | List metafields on one order (V3) | `handleList` in `metafields_tools.go` |
| `orders/management/metafields/set` | R1 | Create or update one order metafield (upsert by namespace+key) | `handleSet` in `metafields_tools.go` |
| `orders/management/products/get` | R0 | Get one order-product row (V2) | `handleGetOrderProduct` in `management_tools.go` |
| `orders/management/shipping_addresses/get` | R0 | Get one shipping address row on an order (V2) | `handleGetShippingAddress` in `subresources_tools.go` |
| `orders/management/shipping_addresses/list` | R0 | List shipping addresses for one order (V2) | `handleListShippingAddresses` in `subresources_tools.go` |
| `orders/management/shipping_addresses/update` | R1 | Update one shipping address row on an order (V2) | `handleUpdateShippingAddress` in `subresources_tools.go` |
| `orders/management/statuses` | R0 | List order statuses (V2) | `handleStatuses` in `management_tools.go` |
| `orders/management/taxes/list` | R0 | List taxes for one order (V2) | `handleListTaxes` in `subresources_tools.go` |
| `orders/management/update` | R2 | Update selected order fields (V2) | `handleUpdate` in `management_tools.go` |
| `orders/management/update_status` | R1 | Update order status (V2) | `handleUpdateStatus` in `management_tools.go` |
| `orders/payments/actions/list` | R0 | List payment actions for one order (V3) | `handleListPaymentActions` in `payment_actions_tools.go` |
| `orders/payments/capture` | R3 | Capture payment for one order (V3) | `handleCapture` in `payment_actions_tools.go` |
| `orders/payments/transactions/list` | R0 | List transactions for one order (V3) | `handleListTransactions` in `payment_actions_tools.go` |
| `orders/payments/void` | R3 | Void payment for one order (V3) | `handleVoid` in `payment_actions_tools.go` |
| `orders/refunds/create` | R3 | Create refund for one order (V3) | `handleCreateRefund` in `payment_actions_tools.go` |
| `orders/refunds/legacy_list` | R0 | List legacy refunds for one order (V2) | `handleListLegacyRefunds` in `payment_actions_tools.go` |
| `orders/refunds/list` | R0 | List refunds for one order (V3) | `handleListRefunds` in `payment_actions_tools.go` |
| `orders/refunds/quote` | R2 | Create refund quote for one order (V3) | `handleCreateRefundQuote` in `payment_actions_tools.go` |

### Arguments

- `orders/fulfillment/shipments/create`: `items[]*`, `order_address_id*`, `order_id*`, `comments`, `shipping_provider`, `tracking_carrier`, `tracking_link`, `tracking_number`
- `orders/fulfillment/shipments/delete`: `order_id*`, `shipment_id*`
- `orders/fulfillment/shipments/get`: `order_id*`, `shipment_id*`
- `orders/fulfillment/shipments/list`: `order_id*`, `limit`, `page`
- `orders/fulfillment/shipments/update`: `order_id*`, `patch{}*`, `shipment_id*`
- `orders/management/count`: `cart_id`, `channel_id`, `customer_id`, `email`, `external_order_id`, `max_date_created`, `max_date_modified`, `max_id`, `max_total`, `min_date_created`, `min_date_modified`, `min_id`, `min_total`, `payment_method`, `status_id`
- `orders/management/coupons/list`: `order_id*`, `limit`, `page`
- `orders/management/create`: `order{}*`
- `orders/management/delete`: `order_id*`
- `orders/management/get`: `order_id*`, `consignment_structure`, `include[]`
- `orders/management/list`: `cart_id`, `channel_id`, `consignment_structure`, `customer_id`, `email`, `external_order_id`, `include[]`, `limit`, `list_all`, `max_date_created`, `max_date_modified`, `max_id`, `max_total`, `min_date_created`, `min_date_modified`, `min_id`, `min_total`, `page`, `payment_method`, `sort`, `status_id`
- `orders/management/messages/list`: `order_id*`, `customer_id`, `is_flagged`, `limit`, `max_date_created`, `max_id`, `min_date_created`, `min_id`, `page`, `status`
- `orders/management/metafields/delete`: `order_id*`, `key`, `metafield_id`, `namespace`
- `orders/management/metafields/list`: `order_id*`, `limit`, `page`
- `orders/management/metafields/set`: `key*`, `namespace*`, `order_id*`, `value*`, `description`, `permission_set`
- `orders/management/products/get`: `order_id*`, `product_id*`
- `orders/management/shipping_addresses/get`: `order_id*`, `shipping_address_id*`
- `orders/management/shipping_addresses/list`: `order_id*`, `limit`, `page`
- `orders/management/shipping_addresses/update`: `order_id*`, `patch{}*`, `shipping_address_id*`
- `orders/management/statuses`: none
- `orders/management/taxes/list`: `order_id*`, `limit`, `page`
- `orders/management/update`: `order_id*`, `patch{}*`
- `orders/management/update_status`: `order_id*`, `status_id*`
- `orders/payments/actions/list`: `order_id*`, `limit`, `page`
- `orders/payments/capture`: `order_id*`
- `orders/payments/transactions/list`: `order_id*`, `limit`, `page`
- `orders/payments/void`: `order_id*`
- `orders/refunds/create`: `order_id*`, `refund{}*`, `transaction_id`
- `orders/refunds/legacy_list`: `order_id*`, `limit`, `page`
- `orders/refunds/list`: `order_id*`, `limit`, `page`, `transaction_id`
- `orders/refunds/quote`: `order_id*`, `quote{}*`
<!-- generated:end -->
