# Full surface check

An on-demand, end-to-end check of a live store. Every call goes through `discover_tools` and `execute_tool`. It creates real sample data in every domain, exercises reads, previews and confirmed writes, verifies the results, then asks whether to keep or delete the data.

**Run it only when someone asks for it**, for example after a batch of domain changes or before a demo. An ordinary request that overlaps a step must not grow into the whole check: see the [Playbook Scope Rules](./AGENT.md#playbook-scope-rules-enforced-for-every-checklist).

| Variant | Covers |
|---|---|
| [D2C check](#d2c-check) | The 8 always-on domains |
| [B2B check](#b2b-check) | Companies, hierarchy, restricted catalog, payment methods, and the three commercial stages. **Run the D2C check first**, because this one reuses its product and category |

On multi-storefront stores, ask which channels to use **before creating anything**.

## Prerequisites

- Confirm the running MCP server reflects the current binary if any tool code
  changed recently: compare `ps -eo pid,lstart,comm | grep bc-mcp-server`
  against `stat -f %Sm bc-mcp-server`; if the process predates the binary,
  ask the operator to reload ([Workflow, step 5](./WORKFLOW.md#5-rebuild-the-binary-and-reload-the-mcp)) before starting.
- For the B2B check only: `BC_B2B_ENABLED=true`. Also check whether **Account
  Hierarchy** is enabled on the store before the subsidiary step
  (B2B step 6) — if `b2b/companies/hierarchy/attach_parent` 404s/403s,
  treat it as environment-gated (not a defect), note it, and continue with
  the rest of the checklist.
- Prefix every created record so strays are easy to spot: `MCP Test *` /
  `mcp-test-*` for D2C artifacts. The B2B category name is the one deliberate
  exception — see B2B step 1.
- Decide nothing about cleanup up front — that's an explicit decision point
  at the end of each variant (D2C step 10, B2B step 13). Don't delete
  anything without the operator's answer.
- **Multi-storefront channel selection (required when MSF is enabled):** before
  creating any sample data in either check, call `catalog/channels/list`
  (prefer `active_only: true` so terminated/deleted Catalyst channels do not
  clutter the operator choice). Do **not** rediscover from
  `discover_tools("")` when this path is already known.
  When the store has more than one active storefront channel
  (`multi_storefront_likely: true` or `active_storefront_channel_count > 1`),
  **ask the operator which storefront channel or channels the run should
  target** — do not assume channel 1, the "default" storefront, or reuse a
  prior run's channel without confirmation. Record the chosen BigCommerce
  `channel_id`(s) and use them for every channel-scoped write in both variants:
  categories (`channel_id`), products (`channel_ids`), customers
  (`origin_channel_id` / `channel_ids`), carts (`channel_id`), and — for B2B —
  the `bc_customer_id` linking pattern in the B2B check. For B2B runs, also confirm the
  chosen channel appears in `b2b/channels/list`. Single-storefront stores may
  skip the question and use the lone active channel implicitly.

## D2C check

1. **Catalog** — `catalog/brands/create` ("MCP Test Brand") →
   `catalog/categories/create` with `name: "MCP Test Category"` and, when MSF
   applies (see [Prerequisites](#prerequisites)), `channel_id: <target channel id>` →
   `catalog/products/create` with an inline `variants` array (two option
   values, e.g. Size: Small/Large), `category_ids`/`brand_id` set, and when
   MSF applies `channel_ids: [<target channel id>]`. Inline `images[].image_url`
   values are HTTP-probed before create (non-2xx fails fast) — resolve public
   URLs first (Wikimedia: `Special:FilePath/…` → final upload URL). Verify via
   `catalog/products/variants/list` → prefer
   `catalog/products/custom_fields/bulk_set` (or `metafields/set`) for product
   metadata.
2. **Customers** — `customers/groups/create` → `customers/create` in that
   group (when MSF applies, also set `origin_channel_id: <target channel id>`
   and `channel_ids: [<target channel id>]`) → `customers/addresses/create`
   → `customers/attributes/create` +
   `customers/attribute_values/upsert`.
   ⚠️ **Quirk:** `customers/addresses/create` requires the **full state
   name** (`"Texas"`), not an abbreviation (`"TX"` 422s).
3. **Marketing** — `marketing/promotions/automatic/create` (a cart-value %
   discount) → `marketing/promotions/coupon/create` →
   `marketing/promotions/coupon/codes/create_single`.
4. **Inventory** — `inventory/locations/list` (note the existing default) →
   `inventory/locations/create` (needs `managed_by_external_source`,
   `time_zone`, and `address.email` + `address.geo_coordinates` — see [Inventory](./components/inventory.md)) →
   `inventory/adjustments/absolute` then `inventory/adjustments/relative` on
   a product variant → verify with `inventory/items/get`.
5. **Storefront** — `storefront/scripts/create` (note the scope warning if
   `visibility: all_pages`).
6. **Webhooks** — `webhooks/create` with an HTTPS destination.
7. **Carts/Checkout** — `carts/cart/create` (line item = the sample variant,
   `customer_id` set; when MSF applies, also `channel_id: <target channel id>`)
   → `carts/checkout/billing_address` →
   `carts/checkout/consignment_add` → `carts/checkout/get` to read
   `available_shipping_options` (should be non-empty for a real address if
   the store has shipping zones configured — if it comes back empty, don't
   assume the store is misconfigured; confirm the client is requesting
   `include=consignments.available_shipping_options`) →
   `carts/checkout/consignment_update` to select one → `carts/checkout/convert`.
8. **Orders** — the converted order lands in **Incomplete** status by design
   (no payment taken by `convert`); follow up with
   `orders/management/update_status` (e.g. → Awaiting Fulfillment) →
   `orders/management/metafields/set` → `orders/management/shipping_addresses/list`
   to get `order_address_id` → `orders/fulfillment/shipments/create`.
9. **Verify** — re-read each created record (list/get) and confirm the
   cross-domain interaction: the cart/order total should reflect the
   automatic promotion's discount from step 3. When MSF applies, also confirm
   the sample product is assigned to the target channel
   (`catalog/products/channel_summary` or `catalog/products/search` with
   `channel_ids`) and the sample customer is scoped to it (`customers/get`:
   `origin_channel_id` / `channel_ids`).
10. **Decision point** — ask the operator: *keep this sample data, or delete
    it now?* Only proceed to delete (reverse dependency order: shipments →
    order → cart/checkout already consumed → webhook → script → inventory
    adjustments are one-way (no delete, just note them) → location →
    coupon code → promotions → customer attribute value/attribute →
    address → customer → group → product → category → brand) on an explicit
    "delete" answer.
    - **Preview-first on destructive deletes:** R3 tools such as
      `catalog/products/delete` and `orders/management/delete` require a
      preview call (no `confirmed`) on the **same targeting** before
      `confirmed=true` — otherwise product delete returns *"no matching
      preview found"* and order delete may not execute as expected.
    - **Verify order cleanup:** after confirming
      `orders/management/delete`, re-fetch with `orders/management/get`.
      On at least one live store, delete returned `"status":"deleted"` while
      the order still existed — note survivors rather than assuming cleanup
      succeeded.

## B2B check

Naming: use `MCP Test Company` (parent) and `MCP Test Company - Subsidiary`
(child) for the two companies. The category name is **`Company Accounts`**
verbatim (not `MCP Test`-prefixed) — it's meant to read like a real
restricted-catalog label, not an obviously-disposable test artifact.

Steps 3–7 assume **Independent Companies** behaviour, the default for B2B Edition stores created since October 2024: BigCommerce doesn't create a customer group for a company, so create the group first and pass its ID as `customer_group_id`. See [Independent vs Dependent Companies](./B2B.md#independent-vs-dependent-companies).

1. **Confirm the target channel from the prerequisites, then validate B2B enablement** —
   the operator should already have chosen the storefront channel before the D2C check
   began (see the prerequisites). Re-use that same `channel_id` here — do **not** pick a
   different channel mid-run. Confirm it also appears in `b2b/channels/list`
   (B2B-enabled storefronts only). Use a concrete example from
   `catalog/channels/list` / `b2b/channels/list` for the target store —
   do not hardcode another environment's channel IDs in playbooks.
2. **Category** — `catalog/categories/create` with `name: "Company Accounts"`
   and `channel_id: <target channel id>` so the category is created in that
   storefront's tree, not implicitly under the wrong storefront.
3. **Create the customer group, restricted to that category, first** —
   `customers/groups/create` with `category_access_type: "specific"` and
   `category_access_categories: [<Company Accounts category ID>]` set at
   creation time (no separate update step needed). This is the native
   BigCommerce mechanism: any storefront login mapped to this group sees
   only that one category and its products.
4. **Assign the D2C sample product to the channel and category** —
   ensure the sample product exists on the target storefront, not just in
   the global catalog. Use `catalog/products/create`/`update` with
   `channel_ids: [<target channel id>]` if needed, then
   `catalog/products/assign_categories` with the product from D2C step 1
   and this category's ID (additive; doesn't remove its existing category).
5. **Pre-create channel-scoped BC customers for every B2B user, then link
   them into B2B by `bc_customer_id`** — this is the key storefront-context
   fix. Do **not** rely on implicit BC-customer creation inside
   `b2b/companies/create` or `b2b/companies/users/bulk_create`, because that
   can land the identity on the wrong storefront in MSF stores. Instead:
   `customers/create` for the parent admin, subsidiary admin, and the later
   Senior/Junior buyers with `origin_channel_id: <target channel id>` and
   `channel_ids: [<target channel id>]`, plus the restricted
   `customer_group_id` from step 3. Then pass the resulting BC customer IDs
   into the B2B tools via `bc_customer_id`.
6. **Create (or update) the parent company with the group attached** —
   `b2b/companies/create` (`company_name`, `company_email`, `company_country`,
   **`company_phone`** — required — plus `admin_first_name`/`admin_last_name`/`admin_email`, plus
   **`bc_customer_id`** = the channel-scoped BC customer from step 5, plus
   **`customer_group_id`** = the group from step 3, plus MSF
   **`origin_channel_id`** / **`channel_ids: [<target channel id>]`** so B2B
   Edition Channel Access matches the intended storefront — omitting these
   lets B2B apply platform defaults that can expand linked BC customers onto
   other B2B-enabled channels) if creating fresh; use
   `b2b/companies/update` with the same `customer_group_id` if reassigning an
   existing company (Independent behavior allows reassignment — Dependent
   does not). Create also provisions the company's first user (role 0,
   admin) automatically **on the linked BC customer** rather than creating a
   new one in an arbitrary storefront context.
   ⚠️ **The `update` response is sparse** — even on a successful
   `customer_group_id` change, the returned company object can come back
   with `bc_group_id: 0` and most other fields blank. The tool
   re-fetches after an update to cover this. If you're unsure, `b2b/companies/get` is the source of truth.
7. **Create the subsidiary company with the same group** — `b2b/companies/create`
   for `MCP Test Company - Subsidiary` with the **same** `bc_customer_id`
   pattern (subsidiary admin's BC customer from step 5), the **same**
   `customer_group_id` from step 3, and the **same** MSF
   `origin_channel_id` / `channel_ids` (per the "shared" scoping decision — do
   not create a second category or group), then
   `b2b/companies/hierarchy/attach_parent` with
   `company_id` = subsidiary, `parent_company_id` = parent.
8. **Create 3 users per company (Admin / Senior / Junior)** — each company
   already has 1 admin user (role 0) from its create call in steps 6/7. Add
   the other two via `b2b/companies/users/bulk_create` (`users_json`, max 10
   per call) with `role: 1` (senior buyer) and `role: 2` (junior buyer),
   each row's **pre-created, channel-scoped** `bc_customer_id` from
   step 5, and per-row **`origin_channel_id` / `channel_ids`** matching the
   target storefront (B2B Create Company User requires `channelIds`). One
   bulk-create call can cover both companies at once
   (`company_id` varies per row), 6 users overall.
9. **Restrict payment methods to Offline-only** — `b2b/payments/list` for
   the store-wide method registry; inspect each entry's `code`/`title` to
   identify which are genuine Offline Payment Methods (e.g. `cheque`/Check,
   COD, bank deposit, in-store pickup, custom manual methods) as opposed to
   gateways/test providers **and** BigCommerce's built-in Gift
   Certificate/Store Credit (those are their own category, not "Offline,"
   even though they might look like a fit) — the endpoint has no explicit
   `is_offline` flag, so this is a manual read, not a filter. Then
   `b2b/companies/payments/list` per company to see current enabled state,
   and `b2b/companies/payments/update` with `updates_json` enabling
   (`isEnabled: true`) every identified Offline method and disabling
   (`isEnabled: false`) anything else currently enabled (in one live run:
   store had `cheque` + a test gateway both enabled by default — disabled
   the gateway, kept `cheque`). Repeat for the subsidiary.
10. **Stage A — Quote → order** — exercise quote conversion on the
    **parent** company (one quote is enough for the surface check). Stages
    B/C are separate steps below; do not treat them as automatic continuations
    outside this checklist.
    1. `b2b/quotes/create` with `quote_json` for the sample product on the
       target `channelId`, buyer `contactInfo` (must be an **object**), and
       shipping address using **`state` / `stateCode`** (not
       `stateOrProvince`). **Always include `companyId`** (the B2B company
       id) — without it the quote appears in the Control Panel but **not**
       in the Buyer Portal; `contactInfo.email` / `companyName` alone do
       **not** link the quote (BC docs + live-confirmed 2026-07-16). Line
       items need **`productId`**, **`variantId`**, **`basePrice`**,
       **`offeredPrice`**, and **`discount`** as **numbers** (string prices
       and missing `variantId` have produced B2B 500s live). Set
       `expiredAt` as **`MM/DD/YYYY`**. For USD stores, `"currency":"USD"`
       is fine — the tool expands it to the object `POST /rfq` requires
       (non-USD: pass a full currency object; see [quote quirks](./components/b2b-quotes-orders.md#api-quirks-confirmed-live)).
       Preview `currency` must be an **object**; if it remains a string,
       restart the MCP server. You may omit `subtotal`/`grandTotal` — with
       `productList` present the tool derives/corrects them from
       `offeredPrice*quantity` (mismatched hand totals used to 422).
       Set `userEmail` to an existing B2B Control Panel system user /
       sales rep (e.g. the store admin email) — a buyer email 422s;
       omitting it can also fail depending on store config.
       Leave the quote **unordered** if you need to verify Buyer Portal
       visibility first — once ordered, `companyId` cannot be attached
       (`422 Quote has already been ordered`).
    2. Prefer **`b2b/quotes/convert_to_order`** with that `quote_id` (and
       optional `payment_method`, e.g. `"Check"`). Prefer **≤3–5**
       `quote_ids` per call when converting many quotes — each id is a
       multi-call pipeline and large batches may hit MCP client timeouts
       (check for a new order before retrying; already-ordered
       quotes return `already_converted`). One preview→confirm runs shipping select (if
       needed), checkout cart, `customer_id` resolution, billing/consignment,
       convert, status update (default `7` Awaiting Payment), and
       `assign_to_order`. Checkout tax may change totals vs quote
       `grandTotal`. Record the BC `order_id` from the response.
       Re-`b2b/quotes/get` and confirm status **Ordered (4)** and
       `bcOrderId` set.
    3. **Manual fallback** (debugging only): `b2b/quotes/shipping/rates` →
       `shipping/select` → `b2b/quotes/checkout` → `carts/cart/update`
       (`customer_id`) → billing/consignment/convert →
       `orders/management/update_status` → `b2b/quotes/assign_to_order`.
       See [Order lifecycle](./B2B.md#order-lifecycle-from-checkout-to-an-invoiceable-b2b-order) for why Incomplete + guest carts
       fail B2B visibility.
11. **Stage B then Stage C (optional, explicit)** — only when the surface
    check includes invoicing / offline payment (this checklist does):
    1. **Stage B:** Prefer `b2b/invoices/create_from_orders` with all BC
       `order_ids` from step 10 (max 10; waits for B2B indexing + `companyId`
       per order). Fall back to single `b2b/invoices/create_from_order` or raw
       `b2b/invoices/create` (`invoice_json` requires `channelId`, and every
       address in `details.header` must include `street2` even as `""`).
    2. **Stage C:** `b2b/payment_records/create_offline` with
       `line_items_json` containing **all** invoices for that company in one
       array. Either pass explicit amounts or omit amounts and set
       `pay_percent` (e.g. `50`) so the tool resolves dollars from each
       invoice's `originalBalance` (shown in preview). Plus `customer_id` =
       the **B2B company id** (string), `currency`, and a memo. Preview
       reports `invoice_count`.
    3. Re-read: `b2b/invoices/get` (confirm balance/status) →
       `b2b/payment_records/get` (or `list`) → `b2b/receipts/list` /
       `b2b/receipts/lines/list_for_receipt` when a receipt appears for the
       payment.
    Outside this checklist, **never continue to Stage B/C unless the operator
    asked for that stage** (see the [commercial playbooks](./B2B.md#playbooks-composable-commercial-stages)).
12. **Verify** — `b2b/companies/hierarchy/get` on the parent (should list the
   subsidiary, and the subsidiary's own `b2b/companies/get` should show
   `parent_company_id`) → `customers/groups/get` on the group ID from step 3
   (confirm `category_access` shows `specific` + the one category) →
   `catalog/categories/products` on the category (confirm the sample product
   is listed) → `b2b/companies/users/list` per company (3 rows each, roles
   0/1/2) → `customers/get` on the linked BC customer IDs used in steps 5/8
   (confirm `origin_channel_id` / `channel_ids` point at the target
   storefront) → `b2b/companies/payments/list` per company (only Offline
   methods enabled) → `b2b/quotes/get` on the quote from step 10 (status
   Ordered / `bcOrderId` set after `convert_to_order` or manual
   `assign_to_order`) → `b2b/invoices/get` + payment/receipt reads from
   step 11 when Stages B/C were run (openBalance reduced; status
   partially-paid or completed).
13. **Decision point** — same as D2C step 10, scoped to all B2B artifacts
   created here: reverse dependency order for commercial artifacts first
   (payment record → receipt lines/receipt if deletable → invoice → order
   if created here → quote, or archive the quote via `b2b/quotes/update`
   with `status=archived`) then users → companies (deleting a company
   cascades to its users and — by default — their linked BC customer
   accounts; see `b2b/companies/delete`'s `delete_bc_customers` flag) plus
   the customer group and the `Company Accounts` category/product assignment.
   Same preview-first and order-delete verification notes as D2C step 10.
