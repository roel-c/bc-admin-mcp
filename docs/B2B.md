# B2B Edition guide

Concepts, setup and playbooks for BigCommerce B2B Edition. For individual tools, open the component page:

| Component | Covers | B2B API paths |
|---|---|---|
| [Companies and users](./components/b2b-companies.md) | Companies, users, addresses, attachments, roles, hierarchy, channels, storefront access | `/companies`, `/users`, `/addresses`, `/channels` |
| [Quotes and orders](./components/b2b-quotes-orders.md) | Quotes, quote shipping, B2B order data | `/rfq`, `/orders` |
| [Invoices and payments](./components/b2b-payments.md) | Invoices, receipts, offline payments, payment methods, credit, net terms | `/ip/invoices`, `/ip/receipts`, `/payments`, `/companies/{id}/payments`, `/credit`, `/payment-terms` |
| [Sales staff and shopping lists](./components/b2b-sales.md) | Sales staff, Super Admins, shopping lists | `/sales-staffs`, `/super-admins`, `/shopping-list` |

## Setup

1. In the BigCommerce control panel, open **Settings → Store-level API accounts** and create an account with the **B2B Edition** scope, plus the other scopes you need.
2. Put its token in `BC_AUTH_TOKEN`.
3. Set `BC_B2B_ENABLED=true` in `.env`.
4. Restart the MCP server. `b2b` now appears in `discover_tools("")`.

Company attachments also need `BC_UPLOAD_DIR` set to a dedicated folder. Uploads are limited to regular files inside it, 10 MB each.

## Authentication

B2B Edition takes the same token as the core API, plus the store hash as a header. There are no extra credentials.

| Header | Value |
|---|---|
| `X-Auth-Token` | `BC_AUTH_TOKEN` |
| `X-Store-Hash` | `BC_STORE_HASH` |

Most resources live at `https://api-b2b.bigcommerce.com/api/v3/io/`. Invoices, receipts and payment records use `https://api-b2b.bigcommerce.com/api/v3/io/ip/`. The client is described in [API clients](./components/client.md).

## Independent vs Dependent Companies

A company's buyers see the products and prices of its linked customer group. How that link works depends on a store-level mode. New stores have used Independent Companies since October 2024. Older stores must ask BigCommerce support to switch, and can't switch back.

| | **Independent Companies** (current default) | **Dependent Companies** (legacy) |
|--|--|--|
| Group on company create | Not auto-created. `bc_group_id` stays `0` unless you pass `customer_group_id` (or a store-configured default group applies) | Auto-created and auto-linked, one-to-one, on every company create/approval |
| Reassignment | Allowed any time via `customer_group_id` on `b2b/companies/update` | Not allowed — the link is permanent once set |
| Multiple companies sharing one group | Supported (e.g. a parent + subsidiary sharing one restricted catalog) | Not supported — always 1:1 |
| Relevant tools | `b2b/companies/create` / `update` (`customer_group_id` param) | Same tools, but `customer_group_id` is ignored — BC manages the group itself |

**On an Independent Companies store, `bc_group_id` never fills in by itself.** Waiting doesn't help: in one live test a company stayed at `0` for over an hour.

To give a company a restricted catalog on an Independent Companies store:

1. Create a category in the target storefront's tree: `catalog/categories/create` with `channel_id`.
2. Create a customer group limited to it: `customers/groups/create` with `category_access_type: "specific"`.
3. Pass the group's ID as `customer_group_id` on `b2b/companies/create` or `b2b/companies/update`.

A parent and its subsidiaries can share one group.

No tool reports which mode a store uses. If a new company gets a `bc_group_id` without you setting one, the store uses Dependent Companies.

## Which storefront a company belongs to

On multi-storefront stores, a company has no storefront of its own: it follows its users. BigCommerce customers and B2B users hold separate channel lists that can disagree. Read [Storefront access](./components/b2b-companies.md#storefront-access-on-multi-storefront-stores) before creating or moving accounts, and ask which storefront to use before creating test data.

## Playbooks: composable commercial stages

**Scope:** Subject to [Playbook Scope Rules](./AGENT.md#playbook-scope-rules-enforced-for-every-checklist). These stages are recommended paths for *how* to complete an in-scope commercial ask — not a pipeline that activates because a prior step finished.

Quote → order, order → invoice, and invoice → payment are **independent stages**. Use only the stage(s) the operator asked for. **Never auto-chain** into the next stage (e.g. do not invoice after converting quotes unless invoicing was requested).

Keep preview→confirm on every R1+ step; prefer batch tools so each confirm covers more work.

| Kind | Meaning |
|------|---------|
| **In-scope stage** | Operator asked for that outcome (or it is a hard prerequisite under Scope Rules §5) |
| **Out-of-scope sibling** | Next commercial stage, restricted-catalog setup, surface-check extras — offer once if helpful; do not start |

| Stage | When to use | Tool(s) | Stop condition |
|------|-------------|---------|----------------|
| A — Quote → order | “Convert these quotes to orders” | `b2b/quotes/convert_to_order` (`quote_ids` ≤ 10, prefer ≤3–5; optional `shipping_method_id`, `status_id` default `7`, `payment_method`) | BC orders exist; quotes Ordered (`bcOrderId` set) |
| B — Order → invoice | “Invoice these orders” | `b2b/invoices/create_from_orders` (`order_ids` ≤ 10) | Invoices exist |
| C — Invoice → payment | “Take payment on these invoices” | `b2b/payment_records/create_offline` (multi-invoice `line_items_json` per company; optional `pay_percent`) | Payment records logged |

### Stage A — quote → order

1. Ensure quotes exist and are convertible (status New / In Process / Updated by Customer).
2. Call `b2b/quotes/convert_to_order` with `quote_ids` (preview, then `confirmed=true`). Prefer **≤3–5 ids per call** — each quote is a multi-call checkout pipeline; batches near 10 may timeout at the MCP client even when server-side work finishes. Already-ordered quotes (`bcOrderId` set) return as `already_converted`. **After a timeout, look for a new order before converting the same quote again:** the order can exist before its quote is linked. If a step fails after the order was created, the error names the order. Finish that one instead. The tool selects shipping if needed, runs checkout, resolves `customer_id` from `contactInfo.email` / company users, converts, sets status (default Awaiting Payment), optionally stamps `payment_method`, and assigns each quote to its order. Expect order totals to include checkout tax (may differ from quote `grandTotal`).
3. Stop. Report `order_id`s. Do **not** continue to Stage B unless asked.

Manual cart/checkout tools (`b2b/quotes/checkout` + `carts/*` + `assign_to_order`) remain available for single-step debugging; prefer `convert_to_order` for batches.

### Stage B — order → invoice

1. Call `b2b/invoices/create_from_orders` with BC `order_ids` (≤ 10). It waits for B2B indexing + `companyId` per order and reports `partial_success` if some fail.
2. Stop. Record invoice ids. Do **not** continue to Stage C unless asked.

Optional follow-up (not required for invoicing): stamp order `payment_method` / external ids via `orders/management/update` — invoice already carries `orderNumber`.

### Stage C — invoice → payment

1. Call `b2b/payment_records/create_offline` with all invoice ids for one company in `line_items_json`, either explicit amounts or `pay_percent` (shown in preview):
   ```json
   {
     "line_items_json": "[{\"invoiceId\":12674572},{\"invoiceId\":12674575}]",
     "pay_percent": 50,
     "customer_id": "10001",
     "currency": "USD"
   }
   ```
2. Verify with `b2b/invoices/get` (open balance down) and optionally `b2b/payment_records/get`.

### Alternate: management-created orders → invoice → pay

When orders are **not** coming from quotes, create them with `orders/management/create` (`customer_id` from enriched `bc_customer_id`, non-Incomplete `status_id`, addresses + products), optionally set PO via `b2b/orders/update`, then use Stage B / C above.

**Don’t:** chain Stage A→B→C without an explicit ask for each stage; one offline-payment or invoice call per order when a batch tool fits; guest/`customer_id: 0` orders (they never get a B2B `companyId`); Incomplete orders (invoice create will fail).

## Order lifecycle: from checkout to an invoiceable B2B order

Confirmed live against a POC store while validating the quote → order → invoice pipeline. This is platform behavior, not specific to this MCP, but it's easy to trip over:

1. **`carts/checkout/convert`** (`POST /v3/checkouts/{id}/orders`) always creates the order in **Incomplete** status by BigCommerce design — this endpoint takes no payment. Incomplete orders sit in a "limbo" state: hidden from both the native Orders dashboard and the B2B Orders panel unless explicitly filtered to show Incomplete orders.
2. A **real payment method must be applied** to move the order out of Incomplete:
   - **Offline methods** (e.g. "Submit for invoicing") cannot be selected via any REST API — BigCommerce's Payments API explicitly does not support offline methods; only a real storefront checkout session can choose one. The resulting order lands in **Awaiting Payment**.
   - **Gateway methods** (credit card) *can* be processed via API using a Payment Access Token against the separate `payments.bigcommerce.com` server — a materially different, more involved flow than anything in this MCP today.
   - The practical path for orders created through `carts/checkout/convert` is to move them out of Incomplete via `orders/management/update_status` (mirrors what a merchant does manually in the admin panel).
3. **B2B-panel visibility is driven by the cart/order's `customer_id`.** If the checkout's customer belongs to a B2B company user, the resulting order gets a `companyId` (after a short async indexing delay — seen up to ~25s) and appears in **both** the native BigCommerce Orders dashboard and the B2B Admin Panel's Orders section. Orders placed with `customer_id: 0` (guest) only ever appear in the native dashboard, never in the B2B panel — confirmed by comparing a guest order, a guest-but-company-linked order, and a real admin-buyer order side by side.
4. **Quote → order linkage depends on how checkout is completed.**
   - **Storefront / Buyer Portal:** completing purchase via the
     `checkoutUrl` from `b2b/quotes/checkout` (typically with
     `isFromQuote=Y`) links the quote to the order natively — the B2B
     frontend calls GraphQL `quoteOrdered`.
   - **Preferred MCP path:** `b2b/quotes/convert_to_order` runs checkout →
     customer/consignment → convert → `update_status` (default Awaiting
     Payment) → `assign_to_order` server-side for up to 10 quotes. Prefer
     this over the manual dance below.
   - **Manual MCP / Management API path:** `b2b/quotes/checkout` only
     creates a cart + URLs. Finishing that cart with
     `carts/checkout/convert` creates a BC order but leaves the quote
     **In Process** with empty `bcOrderId`. You must then
     `orders/management/update_status` off Incomplete and call
     `b2b/quotes/assign_to_order` (`POST /rfq/{quote_id}/ordered` with the
     **BigCommerce** order ID). Live-confirmed 2026-07-22 during the
     MCP-only surface check.
5. Once an order has both a real status (not Incomplete) and, for B2B invoicing, a `companyId`, `b2b/invoices/create_from_order` / `create_from_orders` succeeds. That is **Stage B** — only run it when invoicing was requested (see the playbooks above).

## Not covered

Converting a customer group into a company, which only matters when migrating from Dependent Companies.

## References

- [B2B Edition API overview](https://docs.bigcommerce.com/developer/api-reference/rest/b2b/overview)
- [B2B authentication](https://docs.bigcommerce.com/developer/docs/b2b-edition/getting-started/authentication)
- [B2B API resource table](https://docs.bigcommerce.com/developer/docs/b2b-edition/getting-started/about-our-apis)
