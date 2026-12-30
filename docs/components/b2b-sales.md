# B2B sales staff and shopping lists

Which companies your sales staff and Super Admins look after, and buyers' shopping lists. Needs `BC_B2B_ENABLED=true`. For concepts and playbooks, see the [B2B guide](../B2B.md).

| | |
|---|---|
| **Handlers** | `internal/tools/b2b/sales_staff_tools.go`, `super_admin_tools.go`, `shopping_list_tools.go` |
| **Client** | `internal/bigcommerce/b2b_sales_staff.go`, `b2b_super_admins.go`, `b2b_shopping_lists.go` |
| **Tests** | `go test ./internal/tools/b2b` (`sales_staff_tools_test.go`, `super_admin_tools_test.go`, `shopping_list_tools_test.go`) |
| **OAuth scope** | B2B Edition scope |

**Sales staff** work in the B2B control panel. **Super Admins** are storefront accounts that can act on behalf of a company.

## Limits and behaviour

- **The assignment field name differs.** In `assignments_json`, sales staff rows use `{"companyId", "assignStatus"}`. Super Admin rows use `isAssigned`: `{"companyId", "isAssigned"}` from the Super Admin side, or `{"superAdminId", "isAssigned"}` from the company side.
- Assignment updates change only the rows you send.
- `b2b/super_admins/create` can also convert an existing BigCommerce customer. `b2b/super_admins/bulk_create` takes up to 10 rows. An email can't be changed later.
- `b2b/shopping_lists/list` needs exactly one of `user_id` (B2B user) or `customer_id` (BigCommerce customer).
- In `b2b/shopping_lists/update`, `quantity=0` removes an item, and items you leave out stay as they are.
- `b2b/shopping_lists/create` sends `status` `"0"` (approved) when you omit it. BigCommerce rejects a null status, though its schema only marks `name` as required.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `b2b/companies/super_admins/list` | R0 | List Super Admins assigned to a company | `handleCompanySuperAdminsList` in `super_admin_tools.go` |
| `b2b/companies/super_admins/update_assignments` | R1 | Assign or unassign Super Admins for a company | `handleCompanySuperAdminsUpdateAssignments` in `super_admin_tools.go` |
| `b2b/sales_staff/get` | R0 | Get a sales staff account's company assignments | `handleSalesStaffGet` in `sales_staff_tools.go` |
| `b2b/sales_staff/list` | R0 | List B2B users assigned a Sales Staff role | `handleSalesStaffList` in `sales_staff_tools.go` |
| `b2b/sales_staff/update_assignments` | R1 | Assign or unassign companies for a sales staff account | `handleSalesStaffUpdateAssignments` in `sales_staff_tools.go` |
| `b2b/shopping_lists/create` | R1 | Create a shopping list, optionally with initial items | `handleShoppingListCreate` in `shopping_list_tools.go` |
| `b2b/shopping_lists/delete` | R3 | Permanently delete a shopping list | `handleShoppingListDelete` in `shopping_list_tools.go` |
| `b2b/shopping_lists/get` | R0 | Get a shopping list's detail and items | `handleShoppingListGet` in `shopping_list_tools.go` |
| `b2b/shopping_lists/items/remove` | R2 | Remove a single item from a shopping list | `handleShoppingListItemRemove` in `shopping_list_tools.go` |
| `b2b/shopping_lists/list` | R0 | List shopping lists visible to a buyer | `handleShoppingListList` in `shopping_list_tools.go` |
| `b2b/shopping_lists/update` | R1 | Update a shopping list's fields and/or items | `handleShoppingListUpdate` in `shopping_list_tools.go` |
| `b2b/super_admins/bulk_create` | R1 | Create up to 10 Super Admin accounts in one call | `handleSuperAdminBulkCreate` in `super_admin_tools.go` |
| `b2b/super_admins/companies` | R0 | List the companies assigned to a Super Admin | `handleSuperAdminCompanies` in `super_admin_tools.go` |
| `b2b/super_admins/companies_overview` | R0 | List companies with their assigned-Super-Admin counts | `handleSuperAdminCompaniesOverview` in `super_admin_tools.go` |
| `b2b/super_admins/create` | R1 | Create a Super Admin account | `handleSuperAdminCreate` in `super_admin_tools.go` |
| `b2b/super_admins/get` | R0 | Get a Super Admin's account details | `handleSuperAdminGet` in `super_admin_tools.go` |
| `b2b/super_admins/list` | R0 | List Super Admins with their assigned-company counts | `handleSuperAdminList` in `super_admin_tools.go` |
| `b2b/super_admins/update` | R1 | Update a Super Admin's account details | `handleSuperAdminUpdate` in `super_admin_tools.go` |
| `b2b/super_admins/update_assignments` | R1 | Assign or unassign companies for a Super Admin | `handleSuperAdminUpdateAssignments` in `super_admin_tools.go` |

### Arguments

- `b2b/companies/super_admins/list`: `company_id*`, `limit`, `offset`
- `b2b/companies/super_admins/update_assignments`: `assignments_json*`, `company_id*`
- `b2b/sales_staff/get`: `sales_staff_id*`
- `b2b/sales_staff/list`: `company_id`, `limit`, `offset`, `order_by`, `sort_by`
- `b2b/sales_staff/update_assignments`: `assignments_json*`, `sales_staff_id*`
- `b2b/shopping_lists/create`: `name*`, `channel_id`, `customer_id`, `description`, `items_json`, `status`, `user_id`
- `b2b/shopping_lists/delete`: `shopping_list_id*`, `user_id`
- `b2b/shopping_lists/get`: `shopping_list_id*`, `order_by`, `sort_by`, `user_id`
- `b2b/shopping_lists/items/remove`: `item_id*`, `shopping_list_id*`
- `b2b/shopping_lists/list`: `channel_id`, `created_user_id`, `customer_id`, `limit`, `offset`, `user_id`
- `b2b/shopping_lists/update`: `shopping_list_id*`, `customer_id`, `description`, `items_json`, `name`, `status`, `user_id`
- `b2b/super_admins/bulk_create`: `super_admins_json*`
- `b2b/super_admins/companies`: `super_admin_id*`, `limit`, `offset`
- `b2b/super_admins/companies_overview`: `limit`, `offset`, `order_by`
- `b2b/super_admins/create`: `email*`, `first_name*`, `last_name*`, `channel_ids[]`, `extra_fields_json`, `origin_channel_id`, `phone`, `uuid`
- `b2b/super_admins/get`: `super_admin_id*`
- `b2b/super_admins/list`: `limit`, `offset`, `order_by`
- `b2b/super_admins/update`: `super_admin_id*`, `extra_fields_json`, `first_name`, `last_name`, `phone`, `uuid`
- `b2b/super_admins/update_assignments`: `assignments_json*`, `super_admin_id*`
<!-- generated:end -->
