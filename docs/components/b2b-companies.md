# B2B companies and users

Company accounts, buyer users, addresses, attachments, roles, permissions, account hierarchy, and the storefront channels B2B Edition knows about. Needs `BC_B2B_ENABLED=true`. For concepts and playbooks, see the [B2B guide](../B2B.md).

| | |
|---|---|
| **Handlers** | `internal/tools/b2b/company_tools.go` (companies, users, addresses, attachments), `batch_tools.go` (bulk update, bulk addresses), `role_tools.go`, `hierarchy_tools.go`, `channel_order_tools.go`, `channel_guard.go` (storefront checks) |
| **Client** | `internal/bigcommerce/b2b_companies.go`, `b2b_batch.go`, `b2b_roles.go`, `b2b_hierarchy.go`, `b2b_channels.go` |
| **Tests** | `go test ./internal/tools/b2b` (`company_tools_test.go`, `batch_tools_test.go`, `channel_guard_test.go`, `role_tools_test.go`, `hierarchy_tools_test.go`) |
| **OAuth scope** | B2B Edition scope on the store-level API account |

A company's payment methods, credit and terms are on [B2B invoices and payments](./b2b-payments.md). Its Super Admins are on [B2B sales staff and shopping lists](./b2b-sales.md).

## Codes

| | |
|---|---|
| Company status | 0 pending, 1 approved, 2 rejected, 3 inactive |
| User role | 0 admin, 1 senior buyer, 2 junior buyer |
| Permission level | 1 user, 2 company, 3 company and subsidiaries |

## Limits and behaviour

| Tool | Notes |
|---|---|
| `b2b/companies/create` | Also creates the first admin user, or links an existing customer with `bc_customer_id`. On multi-storefront stores `channel_ids` is required. `customer_group_id` only works with [Independent Companies](../B2B.md#independent-vs-dependent-companies) |
| `b2b/companies/bulk_create`, `b2b/companies/users/bulk_create` | Up to 10 rows, with the same required fields as the single version |
| `b2b/companies/update` | BigCommerce's response is sparse, so the tool re-reads the company before returning |
| `b2b/companies/bulk_update` | Up to 10 rows of snake_case keys. Unknown keys and duplicate IDs are rejected. The preview looks up every company, so a bad ID fails before the write. It can't change storefronts |
| `b2b/companies/delete` | Deletes the company, its users and, by default, their BigCommerce customer accounts. `delete_bc_customers=false` keeps those |
| `b2b/companies/update_catalog` | Read-only on Independent Companies stores |
| `b2b/companies/users/list`, `get` | Fill in `bc_customer_id` by email when B2B Edition leaves it out, so you can use it as a cart or order `customer_id` |
| `b2b/companies/users/update` | `channel_ids` **replaces** the user's storefront access, and is checked after the write |
| `b2b/companies/users/delete` | Keeps the BigCommerce customer |
| `b2b/companies/addresses/bulk_create` | Up to 10 rows across companies. `country_code` can be left out only for US addresses. Warns about several default addresses on one company |
| `b2b/companies/addresses/update` | A full PUT: send the whole address |
| `b2b/companies/attachments/add` | A relative path under `BC_UPLOAD_DIR`, up to 10 MB. Disabled when the variable is unset |
| `b2b/companies/roles/*` | Predefined roles are read-only. `update` replaces the full permission set. `permissions_json` rows are `{code, permissionLevel}` |
| `b2b/companies/hierarchy/*` | Needs Account Hierarchy enabled on the store |
| `b2b/channels/*` | `id` is B2B's internal ID and `channelId` is BigCommerce's. Tools want `channelId` |

**Extra fields:** stores can require custom fields. List them with the `extra_fields` tools and pass `extra_fields_json` (`[{"fieldName", "fieldValue"}]`) on create or update.

## Storefront access on multi-storefront stores

**MSF storefront-channel scoping:** when the target storefront matters (for example a B2B buyer should belong to one specific B2B-enabled channel, not another storefront on the same store), do **not** rely on B2B Edition's implicit BC-customer creation **or** omit B2B `channelIds`. Instead:

1. Create the underlying BigCommerce customers first via `customers/create` with `origin_channel_id` and `channel_ids` set to the target storefront channel.
2. Pass those IDs into `b2b/companies/create` or `b2b/companies/users/create` / `bulk_create` as `bc_customer_id`.
3. Also pass B2B Edition's own `origin_channel_id` / `channel_ids` on company and user create (maps to API `originChannelId` / `channelIds`). These control Buyer Portal **Channel Access**. Omitting them lets B2B Edition apply platform defaults — live-observed on MSF stores to expand linked BC customers' `channel_ids` to include an extra B2B-enabled storefront. The B2B Create Company User API marks `channelIds` as required.

**Where a company's storefront actually lives (learned the hard way):** B2B Edition has **no company-level storefront field**. `POST /companies` accepts `channelIds`/`originChannelId` only at creation, `PUT /companies/{id}` ignores them, and there is no `/companies/{id}/channels` endpoint. The Companies page "Storefront" column is derived from the company's **users' `channelList`** (`GET /users`, `GET /users/{id}`: `[{channelId, channelName}]`). Consequences:

- A BigCommerce customer's `channel_ids` (`customers/get|update`) and a B2B user's `channelList` are **separate records and can disagree**. Fixing the BC customer does not move the B2B user. Always verify with `b2b/companies/users/get|list` (`channels`) or `b2b/companies/get` (`storefronts`, derived), never from the customer record.
- To repair an account on the wrong storefront, call `b2b/companies/users/update` with `channel_ids` for **each** user (admin included). `channel_ids` replaces the list; `originChannelId` and `companyId` are read-only on a user. Re-read afterwards — the tool reports `channel_warning` if the stored list differs from the request.
- `channel_ids` takes the BigCommerce **`channelId`** (e.g. `1741970`), not B2B's internal channel `id` (e.g. `2933`) shown beside it in `b2b/channels/list`. The tools reject the internal id with a hint.
- Guardrails: on a store with more than one B2B channel, `b2b/companies/create`, `bulk_create`, `users/create` and `users/bulk_create` **reject calls that omit `channel_ids`** (B2B Edition would otherwise pick its own default, e.g. the wrong storefront). Unknown channel ids are rejected, and created companies/users are re-read to flag a mismatch. If `GET /channels` is unavailable the guard fails open. `b2b/channels/list` can return empty `name`s — use `catalog/channels/list` for storefront names.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `b2b/channels/get` | R0 | Get a B2B channel by BigCommerce channel ID | `handleChannelGet` in `channel_order_tools.go` |
| `b2b/channels/list` | R0 | List storefront channels known to B2B Edition | `handleChannelList` in `channel_order_tools.go` |
| `b2b/companies/addresses/bulk_create` | R1 | Create up to 10 company addresses (across companies) in one call | `handleAddressBulkCreate` in `batch_tools.go` |
| `b2b/companies/addresses/create` | R1 | Add a new address to a B2B company account | `handleAddressCreate` in `company_tools.go` |
| `b2b/companies/addresses/delete` | R2 | Remove an address from a B2B company account | `handleAddressDelete` in `company_tools.go` |
| `b2b/companies/addresses/list` | R0 | List company addresses with optional billing/shipping filters | `handleAddressList` in `company_tools.go` |
| `b2b/companies/addresses/update` | R1 | Update a B2B company address by ID | `handleAddressUpdate` in `company_tools.go` |
| `b2b/companies/attachments/add` | R1 | Upload a local file as an attachment on a company account | `handleAttachmentAdd` in `company_tools.go` |
| `b2b/companies/attachments/delete` | R2 | Delete a file attachment from a company account | `handleAttachmentDelete` in `company_tools.go` |
| `b2b/companies/attachments/list` | R0 | List files attached to a company account | `handleAttachmentList` in `company_tools.go` |
| `b2b/companies/bulk_create` | R1 | Create up to 10 B2B company accounts in one call | `handleCompanyBulkCreate` in `company_tools.go` |
| `b2b/companies/bulk_update` | R2 | Update profile fields on up to 10 B2B companies in one call | `handleCompanyBulkUpdate` in `batch_tools.go` |
| `b2b/companies/create` | R1 | Create a new B2B company account with an initial admin user | `handleCompanyCreate` in `company_tools.go` |
| `b2b/companies/delete` | R3 | Permanently delete a B2B company account, its users, and linked BC customers | `handleCompanyDelete` in `company_tools.go` |
| `b2b/companies/extra_fields` | R0 | List extra-field definitions configured for companies | `handleCompanyExtraFields` in `company_tools.go` |
| `b2b/companies/get` | R0 | Get full details for a single B2B company account by ID | `handleCompanyGet` in `company_tools.go` |
| `b2b/companies/hierarchy/attach_parent` | R1 | Attach a parent company above a company in the hierarchy | `handleHierarchyAttachParent` in `hierarchy_tools.go` |
| `b2b/companies/hierarchy/detach_subsidiary` | R2 | Remove a subsidiary's parent relationship (splits it into its own hierarchy) | `handleHierarchyDetachSubsidiary` in `hierarchy_tools.go` |
| `b2b/companies/hierarchy/get` | R0 | Get the full account hierarchy (parents + nested subsidiaries) for a company | `handleHierarchyGet` in `hierarchy_tools.go` |
| `b2b/companies/hierarchy/subsidiaries` | R0 | List the subsidiary accounts beneath a company | `handleHierarchySubsidiaries` in `hierarchy_tools.go` |
| `b2b/companies/list` | R0 | List B2B company accounts with optional status/name filters | `handleCompanyList` in `company_tools.go` |
| `b2b/companies/permissions/create` | R1 | Create a custom company permission | `handlePermissionCreate` in `role_tools.go` |
| `b2b/companies/permissions/delete` | R2 | Delete a custom company permission | `handlePermissionDelete` in `role_tools.go` |
| `b2b/companies/permissions/list` | R0 | List company permission definitions | `handlePermissionList` in `role_tools.go` |
| `b2b/companies/permissions/update` | R1 | Update a custom company permission | `handlePermissionUpdate` in `role_tools.go` |
| `b2b/companies/roles/create` | R1 | Create a custom company user role with permissions | `handleRoleCreate` in `role_tools.go` |
| `b2b/companies/roles/delete` | R2 | Delete a custom company user role | `handleRoleDelete` in `role_tools.go` |
| `b2b/companies/roles/get` | R0 | Get a company user role by ID | `handleRoleGet` in `role_tools.go` |
| `b2b/companies/roles/list` | R0 | List company user roles (predefined and custom) | `handleRoleList` in `role_tools.go` |
| `b2b/companies/roles/update` | R1 | Update a custom company user role (predefined roles are read-only) | `handleRoleUpdate` in `role_tools.go` |
| `b2b/companies/set_status` | R2 | Approve, reject, or deactivate a B2B company account | `handleCompanySetStatus` in `company_tools.go` |
| `b2b/companies/update` | R1 | Update a B2B company's profile fields (preview then confirm) | `handleCompanyUpdate` in `company_tools.go` |
| `b2b/companies/update_catalog` | R2 | Assign a price list / catalog to a company | `handleCompanyUpdateCatalog` in `company_tools.go` |
| `b2b/companies/users/bulk_create` | R1 | Create up to 10 buyer portal users in one call | `handleUserBulkCreate` in `company_tools.go` |
| `b2b/companies/users/create` | R1 | Create a buyer portal user and assign them to a company | `handleUserCreate` in `company_tools.go` |
| `b2b/companies/users/delete` | R2 | Remove a buyer portal user from the B2B Edition portal | `handleUserDelete` in `company_tools.go` |
| `b2b/companies/users/extra_fields` | R0 | List extra-field definitions configured for company users | `handleUserExtraFields` in `company_tools.go` |
| `b2b/companies/users/get` | R0 | Get a single buyer portal user by B2B user ID (includes extra fields) | `handleUserGet` in `company_tools.go` |
| `b2b/companies/users/get_by_customer` | R0 | Get the buyer portal user linked to a BigCommerce customer ID | `handleUserGetByCustomer` in `company_tools.go` |
| `b2b/companies/users/list` | R0 | List buyer portal users for a company or across all companies | `handleUserList` in `company_tools.go` |
| `b2b/companies/users/update` | R1 | Update a buyer portal user's name, phone, role, or storefront channels | `handleUserUpdate` in `company_tools.go` |

### Arguments

- `b2b/channels/get`: `channel_id*`
- `b2b/channels/list`: none
- `b2b/companies/addresses/bulk_create`: `addresses_json*`
- `b2b/companies/addresses/create`: `address_line1*`, `city*`, `company_id*`, `country*`, `address_line2`, `country_code`, `first_name`, `is_billing`, `is_default_billing`, `is_default_shipping`, `is_shipping`, `label`, `last_name`, `phone`, `state`, `state_code`, `zip_code`
- `b2b/companies/addresses/delete`: `address_id*`
- `b2b/companies/addresses/list`: `city`, `company_id`, `country`, `is_billing`, `is_shipping`
- `b2b/companies/addresses/update`: `address_id*`, `address_line1*`, `city*`, `company_id*`, `country*`, `address_line2`, `country_code`, `first_name`, `is_billing`, `is_default_billing`, `is_default_shipping`, `is_shipping`, `label`, `last_name`, `phone`, `state`, `state_code`, `zip_code`
- `b2b/companies/attachments/add`: `company_id*`, `file_path*`
- `b2b/companies/attachments/delete`: `attachment_id*`, `company_id*`
- `b2b/companies/attachments/list`: `company_id*`
- `b2b/companies/bulk_create`: `companies_json*`
- `b2b/companies/bulk_update`: `companies_json*`
- `b2b/companies/create`: `admin_email*`, `admin_first_name*`, `admin_last_name*`, `company_country*`, `company_email*`, `company_name*`, `company_phone*`, `bc_customer_id`, `channel_ids[]`, `company_address1`, `company_city`, `company_state`, `company_zip`, `customer_group_id`, `extra_fields_json`, `origin_channel_id`
- `b2b/companies/delete`: `company_id*`, `delete_bc_customers`
- `b2b/companies/extra_fields`: `limit`, `offset`
- `b2b/companies/get`: `company_id*`
- `b2b/companies/hierarchy/attach_parent`: `company_id*`, `parent_company_id*`
- `b2b/companies/hierarchy/detach_subsidiary`: `child_company_id*`, `company_id*`
- `b2b/companies/hierarchy/get`: `company_id*`, `limit`, `offset`
- `b2b/companies/hierarchy/subsidiaries`: `company_id*`, `limit`, `offset`
- `b2b/companies/list`: `company_name`, `email`, `status`
- `b2b/companies/permissions/create`: `code*`, `description*`, `name*`, `module_name`
- `b2b/companies/permissions/delete`: `permission_id*`
- `b2b/companies/permissions/list`: `q`
- `b2b/companies/permissions/update`: `code*`, `description*`, `name*`, `permission_id*`, `module_name`
- `b2b/companies/roles/create`: `name*`, `permissions_json*`
- `b2b/companies/roles/delete`: `role_id*`
- `b2b/companies/roles/get`: `role_id*`
- `b2b/companies/roles/list`: `limit`, `offset`, `q`
- `b2b/companies/roles/update`: `name*`, `permissions_json*`, `role_id*`
- `b2b/companies/set_status`: `action*`, `company_id*`
- `b2b/companies/update`: `company_id*`, `company_address1`, `company_city`, `company_country`, `company_email`, `company_name`, `company_phone`, `company_state`, `company_zip`, `customer_group_id`, `description`, `extra_fields_json`
- `b2b/companies/update_catalog`: `catalog_id*`, `company_id*`
- `b2b/companies/users/bulk_create`: `users_json*`
- `b2b/companies/users/create`: `company_id*`, `email*`, `first_name*`, `last_name*`, `role*`, `bc_customer_id`, `channel_ids[]`, `extra_fields_json`, `origin_channel_id`, `phone`
- `b2b/companies/users/delete`: `user_id*`
- `b2b/companies/users/extra_fields`: `limit`, `offset`
- `b2b/companies/users/get`: `user_id*`
- `b2b/companies/users/get_by_customer`: `bc_customer_id*`
- `b2b/companies/users/list`: `company_id`, `email`, `role`
- `b2b/companies/users/update`: `user_id*`, `channel_ids[]`, `first_name`, `last_name`, `phone`, `role`
<!-- generated:end -->
