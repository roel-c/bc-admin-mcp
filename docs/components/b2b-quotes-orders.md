# B2B quotes and orders

Sales quotes from draft to order, and the B2B data attached to orders (company, PO number, extra fields). Needs `BC_B2B_ENABLED=true`. For step-by-step stages, see the [commercial playbooks](../B2B.md#playbooks-composable-commercial-stages).

| | |
|---|---|
| **Handlers** | `internal/tools/b2b/quote_tools.go` (CRUD, checkout, shipping; `parseQuoteJSONBody` normalises money and currency), `quote_convert_tools.go`, `quote_email_tools.go`, `channel_order_tools.go` (orders), `order_index_wait.go` |
| **Client** | `internal/bigcommerce/b2b_quotes.go`, `b2b_orders.go` |
| **Tests** | `go test ./internal/tools/b2b` (`quote_tools_test.go`, `quote_convert_tools_test.go`, `channel_order_tools_test.go`, `batch_tools_test.go`) |
| **OAuth scope** | B2B Edition scope. Converting quotes also uses the cart, checkout and order scopes |

Quote status: 0 new, 2 in process, 3 updated by customer, 4 ordered, 5 expired.

## Limits and behaviour

| Tool | Notes |
|---|---|
| `b2b/quotes/create`, `b2b/quotes/update` | Raw body in `quote_json`. The buyer sees it at once unless `allowCheckout=false`. On update, `productList` replaces every line |
| `b2b/quotes/convert_to_order` | Up to 10 quotes, but prefer 3–5: each takes 8–12 requests, and large batches can outlast the client's timeout. Ordered quotes return `already_converted`. **Check for a new order before repeating a failed or timed-out call**: the order exists before its quote is linked, and an error after that point names it. Stops at the order: no invoice, no payment |
| `b2b/quotes/checkout`, `b2b/quotes/assign_to_order` | The manual route. Checkout needs status New, In Process or Updated by Customer. After `carts/checkout/convert` you must assign the order yourself |
| `b2b/quotes/send_email` | **Sends a real email**, always to the quote's `contactInfo.email`, with up to 10 CC. The preview shows the recipients |
| `b2b/quotes/delete` | To hide a quote instead, update it with `status=archived` |
| `b2b/quotes/shipping/rates` | Needs a shipping address on the quote |
| `b2b/quotes/shipping/select` | `shipping_method_id`, or `custom_name` with `custom_cost` |
| `b2b/orders/list` | **One page per call** (`limit` 50 by default, 250 at most), with `total_count` and `next_offset`. Includes B2C and guest orders unless filtered by `company_id` |
| `b2b/orders/get`, `b2b/orders/update` | Take the BigCommerce order ID, and wait briefly for B2B indexing |
| `b2b/orders/reassign` | Dependent Companies stores only |

There is no `b2b/orders/create`, on purpose. BigCommerce's `POST /orders` only attaches B2B data within 10 seconds of the order being placed. Use `b2b/orders/update` instead.

## API quirks confirmed live

- Quote IDs are **integers**; invoice/receipt IDs are strings.
- **`companyId` is required for Buyer Portal visibility.** Without it, quotes
  show in the Control Panel with empty `companyInfo: {}` but do not appear for
  company buyers. `contactInfo.email` / `companyName` alone do not link the
  quote. Ordered quotes cannot be patched with `companyId` afterward
  (`422 Quote has already been ordered`).
- `expiredAt` must be `MM/DD/YYYY` (BC's own 422 message has an unrendered `%D` template placeholder — cosmetic bug on their side).
- `POST /rfq` requires `discount` (top-level) and each `productList` item needs `basePrice` + `offeredPrice` + `discount` (prefer numbers; include `variantId`), none of which are marked required in the OpenAPI schema.
- **`currency` must be an object** on `POST /rfq` (a bare `"USD"` string 422s). `b2b/quotes/create` / `update` expand an ISO code string before send: **`USD`** gets the full display object (`token` `$`, `location` `left`, decimal/thousands tokens, `decimalPlaces` 2, `currencyExchangeRate` `"1.0000000000"`); other codes get a thin object (`currencyCode` + exchange rate `1.0` only). Pass a full currency object for non-USD / multi-currency stores (passthrough; no store-currency lookup). Money fields remain rounded to 2 decimals regardless.
- **`subtotal` / `grandTotal` must match `productList`.** BC returns `422 Grand total amount not match for product list details` when they diverge. With `productList` present, create/update **derive** `subtotal = sum(offeredPrice*quantity)` and `grandTotal = subtotal − top-level discount`, overwriting missing or wrong values (preview surfaces `warnings`). Agents may omit totals.
- **Checkout recalculates tax.** `b2b/quotes/convert_to_order` builds a real cart/checkout; order totals (and line `price_inc_tax`) can differ from the quote's `grandTotal` / pre-tax line prices. Jurisdiction (shipping address) drives the difference — convert does not preserve quote totals 1:1.
- `PUT /rfq/{id}/shipping-rate` (select) returns `data: []` on success, not the updated quote — don't expect quote detail back from that call.
- `/rfq/{id}/shipping-rates` (plural, GET) vs `/rfq/{id}/shipping-rate` (singular, PUT/DELETE) — mixing them returns BC's own 405.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `b2b/orders/assign_customer_orders` | R2 | Assign a customer's historical orders to their company | `handleOrderAssignCustomer` in `channel_order_tools.go` |
| `b2b/orders/extra_fields` | R0 | List extra-field definitions configured for orders | `handleOrderExtraFields` in `channel_order_tools.go` |
| `b2b/orders/get` | R0 | Get the B2B view of an order (PO number, company, extra fields) | `handleOrderGet` in `channel_order_tools.go` |
| `b2b/orders/list` | R0 | List orders with B2B data (company, PO number, extra fields), one page at a time | `handleOrderList` in `channel_order_tools.go` |
| `b2b/orders/reassign` | R2 | Reassign a customer's orders to a company by customer group (Dependent-behavior stores only) | `handleOrderReassign` in `channel_order_tools.go` |
| `b2b/orders/update` | R1 | Set an order's PO number and/or extra fields | `handleOrderUpdate` in `channel_order_tools.go` |
| `b2b/quotes/assign_to_order` | R2 | Associate an existing BigCommerce order with a quote | `handleQuoteAssignToOrder` in `quote_tools.go` |
| `b2b/quotes/checkout` | R1 | Generate cart and checkout URLs for a quote | `handleQuoteCheckout` in `quote_tools.go` |
| `b2b/quotes/convert_to_order` | R2 | Convert up to 10 quotes into BigCommerce orders (stops at Ordered; no invoice/payment) | `handleQuoteConvertToOrder` in `quote_convert_tools.go` |
| `b2b/quotes/create` | R1 | Create a new sales quote (visible to the buyer immediately) | `handleQuoteCreate` in `quote_tools.go` |
| `b2b/quotes/delete` | R3 | Permanently delete a quote | `handleQuoteDelete` in `quote_tools.go` |
| `b2b/quotes/extra_fields` | R0 | List extra-field definitions configured for quotes | `handleQuoteExtraFields` in `quote_tools.go` |
| `b2b/quotes/get` | R0 | Get full quote detail (line items, addresses, shipping, messages) | `handleQuoteGet` in `quote_tools.go` |
| `b2b/quotes/list` | R0 | List sales quotes with filters and sorting | `handleQuoteList` in `quote_tools.go` |
| `b2b/quotes/pdf_export` | R0 | Get a download link for a backend-detail PDF of a quote | `handleQuotePDFExport` in `quote_tools.go` |
| `b2b/quotes/send_email` | R3 | Email a quote to its buyer using a built-in quote email template | `handleQuoteSendEmail` in `quote_email_tools.go` |
| `b2b/quotes/shipping/custom_methods` | R0 | List store-wide custom shipping methods enabled for quotes | `handleQuoteShippingCustomMethods` in `quote_tools.go` |
| `b2b/quotes/shipping/rates` | R0 | Get available static/real-time shipping rates for a quote | `handleQuoteShippingRates` in `quote_tools.go` |
| `b2b/quotes/shipping/remove` | R2 | Remove the shipping method currently assigned to a quote | `handleQuoteShippingRemove` in `quote_tools.go` |
| `b2b/quotes/shipping/select` | R1 | Assign a shipping method to a quote | `handleQuoteShippingSelect` in `quote_tools.go` |
| `b2b/quotes/update` | R1 | Update an existing quote (partial update, except line items) | `handleQuoteUpdate` in `quote_tools.go` |

### Arguments

- `b2b/orders/assign_customer_orders`: `customer_id*`
- `b2b/orders/extra_fields`: `limit`, `offset`
- `b2b/orders/get`: `bc_order_id*`
- `b2b/orders/list`: `bc_order_id`, `channel_ids[]`, `company_id`, `created_after`, `created_before`, `limit`, `modified_after`, `modified_before`, `offset`, `order_by`, `show_extra`, `sort_by`
- `b2b/orders/reassign`: `bc_group_id*`, `customer_id*`
- `b2b/orders/update`: `bc_order_id*`, `extra_fields_json`, `po_number`
- `b2b/quotes/assign_to_order`: `order_id*`, `quote_id*`
- `b2b/quotes/checkout`: `quote_id*`
- `b2b/quotes/convert_to_order`: `quote_ids[]*`, `payment_method`, `shipping_method_id`, `status_id`
- `b2b/quotes/create`: `quote_json*`
- `b2b/quotes/delete`: `quote_id*`
- `b2b/quotes/extra_fields`: `limit`, `offset`
- `b2b/quotes/get`: `quote_id*`
- `b2b/quotes/list`: `company`, `created_by`, `limit`, `offset`, `order_by`, `q`, `quote_number`, `quote_title`, `sales_rep`, `sort_by`, `status`
- `b2b/quotes/pdf_export`: `quote_id*`, `currency_json`
- `b2b/quotes/send_email`: `quote_id*`, `template*`, `attach_pdf`, `cc[]`, `email`, `language`
- `b2b/quotes/shipping/custom_methods`: none
- `b2b/quotes/shipping/rates`: `quote_id*`
- `b2b/quotes/shipping/remove`: `quote_id*`
- `b2b/quotes/shipping/select`: `quote_id*`, `custom_cost`, `custom_name`, `shipping_method_id`
- `b2b/quotes/update`: `quote_id*`, `quote_json*`
<!-- generated:end -->
