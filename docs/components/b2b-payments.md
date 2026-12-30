# B2B invoices and payments

Invoices, receipts, offline payment records, and each company's payment methods, credit and net terms. Needs `BC_B2B_ENABLED=true`. For step-by-step stages, see the [commercial playbooks](../B2B.md#playbooks-composable-commercial-stages).

| | |
|---|---|
| **Handlers** | `internal/tools/b2b/invoice_tools.go` (invoices and receipts), `payment_record_tools.go`, `payment_tools.go` (methods, credit, terms), `order_index_wait.go` |
| **Client** | `internal/bigcommerce/b2b_invoices.go`, `b2b_payment_records.go`, `b2b_payments.go` |
| **Tests** | `go test ./internal/tools/b2b` (`invoice_tools_test.go`, `payment_record_tools_test.go`, `payment_tools_test.go`) |
| **OAuth scope** | B2B Edition scope |

**Two base URLs.** Invoices, receipts and payment records use the `/ip` base. Payment methods, credit and terms use the standard B2B base.

## Limits and behaviour

| Tool | Notes |
|---|---|
| `b2b/invoices/create_from_order`, `create_from_orders` | Take BigCommerce order IDs (up to 10), wait for B2B indexing and a `companyId`, then look up B2B's own order ID. Incomplete and guest orders fail |
| `b2b/invoices/create` | Raw `invoice_json`. Needs `channelId`, and every address in `details.header` needs `street2`, even if empty |
| `b2b/invoices/update` | `details` is replaced, not merged |
| `b2b/payment_records/create_offline` | One call can cover several invoices of the same company in `line_items_json`. `pay_percent` (1–100) fills in missing amounts from each invoice's `originalBalance` |
| `b2b/payment_records/perform_operation` | Check `b2b/payment_records/operations` first for what's allowed |
| `b2b/payments/active_methods` | Can filter by `company_id` |
| `b2b/companies/credit/get` | Fails when Company Credit is off for the store |

## API quirks confirmed live

- Invoice/receipt/receipt-line/payment-record IDs are **strings**; global `/payments` uses `id`/`paymentCode` while `/companies/{id}/payments` uses `paymentId`/`code` for the same concepts — different field names for the same data, not a documentation error.
- **`POST /orders/{orderId}/invoices` (`create_from_order`) takes B2B Edition's own internal order ID, not the BigCommerce order ID** — they are different numbers (`GetB2BOrder`'s `id` field vs. its `bcOrderId` field). Passing the BC order ID returns a 404 "Order does not exist" even for a real, existing order. The tool resolves this automatically via a `b2b/orders/get`-equivalent lookup before calling the endpoint, so callers only ever need to supply the familiar BC order ID.
- **User `bcCustomerId` is often omitted** on list/get (and may appear as `bcId` on bulk-create responses). `b2b/companies/users/list`, `get`, and `create` enrich `bc_customer_id` by matching user emails to core customers so agents can use it as cart/order `customer_id` without a separate `customers/list` round-trip.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `b2b/companies/credit/get` | R0 | Get a company's credit settings | `handleCompanyCreditGet` in `payment_tools.go` |
| `b2b/companies/credit/update` | R2 | Update a company's credit settings | `handleCompanyCreditUpdate` in `payment_tools.go` |
| `b2b/companies/payment_terms/get` | R0 | Get a company's net-terms (payment-on-terms) settings | `handleCompanyPaymentTermsGet` in `payment_tools.go` |
| `b2b/companies/payment_terms/update` | R2 | Update a company's net-terms settings | `handleCompanyPaymentTermsUpdate` in `payment_tools.go` |
| `b2b/companies/payments/list` | R0 | List payment methods and their enabled state for a company | `handleCompanyPaymentsList` in `payment_tools.go` |
| `b2b/companies/payments/update` | R2 | Enable or disable payment methods for a company | `handleCompanyPaymentsUpdate` in `payment_tools.go` |
| `b2b/invoices/create` | R2 | Create an invoice from a raw JSON body | `handleInvoiceCreate` in `invoice_tools.go` |
| `b2b/invoices/create_from_order` | R2 | Generate an invoice from an existing BigCommerce order | `handleInvoiceCreateFromOrder` in `invoice_tools.go` |
| `b2b/invoices/create_from_orders` | R2 | Generate invoices from multiple BigCommerce orders in one call | `handleInvoiceCreateFromOrders` in `invoice_tools.go` |
| `b2b/invoices/delete` | R3 | Permanently delete an invoice | `handleInvoiceDelete` in `invoice_tools.go` |
| `b2b/invoices/download_pdf` | R0 | Get a download link for an invoice's PDF | `handleInvoiceDownloadPDF` in `invoice_tools.go` |
| `b2b/invoices/extra_fields` | R0 | List extra-field definitions configured for invoices | `handleInvoiceExtraFields` in `invoice_tools.go` |
| `b2b/invoices/get` | R0 | Get invoice detail by invoice ID | `handleInvoiceGet` in `invoice_tools.go` |
| `b2b/invoices/list` | R0 | List B2B invoices with filters and sorting | `handleInvoiceList` in `invoice_tools.go` |
| `b2b/invoices/update` | R2 | Update an invoice from a raw JSON body | `handleInvoiceUpdate` in `invoice_tools.go` |
| `b2b/payment_records/create_offline` | R2 | Log a new offline payment against one or more invoices | `handlePaymentRecordCreateOffline` in `payment_record_tools.go` |
| `b2b/payment_records/delete` | R3 | Permanently delete a payment record | `handlePaymentRecordDelete` in `payment_record_tools.go` |
| `b2b/payment_records/get` | R0 | Get a payment record's detail | `handlePaymentRecordGet` in `payment_record_tools.go` |
| `b2b/payment_records/list` | R0 | List payment records logged against invoices | `handlePaymentRecordList` in `payment_record_tools.go` |
| `b2b/payment_records/operations` | R0 | Get the operations currently allowed on a payment record | `handlePaymentRecordOperations` in `payment_record_tools.go` |
| `b2b/payment_records/perform_operation` | R2 | Perform a lifecycle operation on a payment record | `handlePaymentRecordPerformOperation` in `payment_record_tools.go` |
| `b2b/payment_records/transactions` | R0 | List a payment record's transaction history | `handlePaymentRecordTransactions` in `payment_record_tools.go` |
| `b2b/payment_records/update_offline` | R2 | Update an existing offline payment record | `handlePaymentRecordUpdateOffline` in `payment_record_tools.go` |
| `b2b/payment_records/update_processing_status` | R2 | Directly set a payment record's processing status | `handlePaymentRecordUpdateProcessingStatus` in `payment_record_tools.go` |
| `b2b/payments/active_methods` | R0 | List currently-enabled payment methods across companies | `handlePaymentsActiveMethods` in `payment_tools.go` |
| `b2b/payments/list` | R0 | List the store's payment method definitions | `handlePaymentsList` in `payment_tools.go` |
| `b2b/receipts/delete` | R3 | Permanently delete a receipt | `handleReceiptDelete` in `invoice_tools.go` |
| `b2b/receipts/get` | R0 | Get a payment receipt by ID | `handleReceiptGet` in `invoice_tools.go` |
| `b2b/receipts/lines/delete` | R2 | Permanently delete a single receipt line | `handleReceiptLineDelete` in `invoice_tools.go` |
| `b2b/receipts/lines/get` | R0 | Get a single receipt line item | `handleReceiptLineGet` in `invoice_tools.go` |
| `b2b/receipts/lines/list_all` | R0 | List receipt line items across all receipts | `handleReceiptLinesListAll` in `invoice_tools.go` |
| `b2b/receipts/lines/list_for_receipt` | R0 | List line items belonging to one receipt | `handleReceiptLinesListForReceipt` in `invoice_tools.go` |
| `b2b/receipts/list` | R0 | List B2B payment receipts | `handleReceiptList` in `invoice_tools.go` |

### Arguments

- `b2b/companies/credit/get`: `company_id*`
- `b2b/companies/credit/update`: `company_id*`, `available_credit`, `credit_currency`, `credit_enabled`, `credit_hold`, `limit_purchases`
- `b2b/companies/payment_terms/get`: `company_id*`
- `b2b/companies/payment_terms/update`: `company_id*`, `is_enabled*`, `payment_terms*`
- `b2b/companies/payments/list`: `company_id*`
- `b2b/companies/payments/update`: `company_id*`, `updates_json*`
- `b2b/invoices/create`: `invoice_json*`
- `b2b/invoices/create_from_order`: `order_id*`
- `b2b/invoices/create_from_orders`: `order_ids[]*`
- `b2b/invoices/delete`: `invoice_id*`
- `b2b/invoices/download_pdf`: `invoice_id*`
- `b2b/invoices/extra_fields`: `limit`, `offset`
- `b2b/invoices/get`: `invoice_id*`
- `b2b/invoices/list`: `customer_id`, `limit`, `offset`, `order_by`, `q`, `search_by`, `sort_by`, `status`
- `b2b/invoices/update`: `invoice_id*`, `invoice_json*`
- `b2b/payment_records/create_offline`: `line_items_json*`, `currency`, `customer_id`, `external_customer_id`, `external_id`, `memo`, `pay_percent`, `payer_customer_id`, `payer_name`, `processing_status`
- `b2b/payment_records/delete`: `payment_id*`
- `b2b/payment_records/get`: `payment_id*`
- `b2b/payment_records/list`: `limit`, `offset`
- `b2b/payment_records/operations`: `payment_id*`
- `b2b/payment_records/perform_operation`: `operation_code*`, `payment_id*`
- `b2b/payment_records/transactions`: `payment_id*`
- `b2b/payment_records/update_offline`: `payment_id*`, `currency`, `customer_id`, `external_customer_id`, `external_id`, `line_items_json`, `memo`, `payer_customer_id`, `payer_name`, `processing_status`
- `b2b/payment_records/update_processing_status`: `payment_id*`, `processing_status*`
- `b2b/payments/active_methods`: `company_id`, `limit`, `offset`, `order_by`, `q`, `sort_by`
- `b2b/payments/list`: none
- `b2b/receipts/delete`: `receipt_id*`
- `b2b/receipts/get`: `receipt_id*`
- `b2b/receipts/lines/delete`: `line_id*`, `receipt_id*`
- `b2b/receipts/lines/get`: `line_id*`, `receipt_id*`
- `b2b/receipts/lines/list_all`: `limit`, `offset`, `order_by`, `q`, `search_by`, `sort_by`
- `b2b/receipts/lines/list_for_receipt`: `receipt_id*`, `limit`, `offset`
- `b2b/receipts/list`: `limit`, `offset`, `order_by`, `q`, `search_by`, `sort_by`
<!-- generated:end -->
