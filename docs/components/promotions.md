# Promotions and coupons

Automatic promotions, coupon promotions, coupon codes and store-wide promotion settings.

| | |
|---|---|
| **Handlers** | `internal/tools/promotions/`: `automatic_tools.go`, `coupon_tools.go`, `coupon_codes_tools.go`, `coupon_codes_bulk_tools.go` (find, reschedule, import), `lifecycle_tools.go` (archive, tasks), `settings_tools.go` |
| **Rule validation** | `validation.go`, shared by automatic and coupon promotions |
| **Client** | `internal/bigcommerce/promotions.go`, `coupon_codes.go` |
| **Tests** | `go test ./internal/tools/promotions`, `go test ./internal/bigcommerce -run Promotion` |
| **OAuth scope** | `store_v2_marketing` (`store_v2_marketing_read_only` for reads) |
| **API detail** | [Reference 6.14](../BC-API-Reference.md#614-promotions--coupons), including the full rule schema |

## Rules that matter

- **The two types never mix.** `marketing/promotions/automatic` only handles `AUTOMATIC` promotions, and `marketing/promotions/coupon` only `COUPON`. Each refuses the other and names the right tool.
- **Updates fetch, merge and PUT.** `patch` overrides top-level fields. `patch.rules` replaces every rule, with a warning. `rules_patch=[{index, replace_with}]` changes single rules. `id`, `redemption_type`, `current_uses` and `created_from` can't be patched.
- **Coupon codes can't be edited.** Delete and recreate them. Only their schedule can change.
- **Archiving a coupon promotion deletes all its codes.** Unarchiving doesn't bring them back.
- Rules are checked before the API call: action, condition and item-matcher shapes, discount type, notifications, currency and customer groups. Previews warn at 100 or more enabled promotions, or more than 10 rules.

## Limits and behaviour

| Tool | Notes |
|---|---|
| `automatic/list`, `coupon/list` | Sort by `id`, `name`, `priority` or `start_date`. Automatic can filter by `is_featured`. Coupon can filter by exact `code` |
| `automatic/create`, `coupon/create` | One promotion per call. `redemption_type` is always set by the tool |
| `marketing/promotions/coupon/create` | `coupon_type` is `SINGLE` or `BULK`. `coupon_overrides_other_promotions=true` requires `can_be_used_with_other_promotions=false`. `multiple_codes` is BULK only. The deprecated `coupon_overrides_automatic_when_offering_higher_discounts` is rejected |
| `automatic/set_status`, `coupon/set_status` | `ENABLED` or `DISABLED`. Returns `noop` if nothing changes |
| `automatic/delete`, `coupon/delete` | Up to 40 IDs (BigCommerce allows 50). BigCommerce returns 422 while codes are attached |
| `marketing/promotions/coupon/delete` | `delete_codes_first=true` deletes attached codes first, up to 1,000 per promotion |
| `marketing/promotions/coupon/codes/list` | Cursor pagination with `before` and `after`. Dates accept RFC3339 or Unix seconds |
| `marketing/promotions/coupon/codes/create_single` | Up to 50 characters: letters, numbers, spaces, `_` and `-`. Warns when the promotion's `max_uses` overrides the code's |
| `marketing/promotions/coupon/codes/generate_bulk` | BULK promotions only, up to 250 codes. `code_length` is 6–16 (random part only). `prefix` and `suffix` take up to 20 of `A-Z0-9_-`. `delimiter` is `_` or `-`. Total length up to 50. Returns the new codes in `codes`. `format` is rejected; `length` and `separator` still work as aliases |
| `marketing/promotions/coupon/codes/delete` | Up to 40 IDs |
| `marketing/promotions/coupon/codes/delete_by_code` | Looks the code up first and returns `not_found` if it isn't there |
| `marketing/promotions/coupon/codes/reschedule` | Up to 250 codes of a BULK promotion, all or nothing. Give either `schedule` or `clear_schedule=true`. The window must fit inside the promotion's dates |
| `marketing/promotions/coupon/codes/import` | CSV as inline `csv` or a `file_path` under `BC_UPLOAD_DIR` (20 MB). Every row is checked locally, and up to 20 bad rows are reported by line. Runs in the background, one import per store |
| `marketing/promotions/archive`, `unarchive` | Up to 40 IDs of either type. Archiving clears featured status. Unarchived promotions go to the bottom of the priority list |
| `marketing/promotions/latest_task` | Follows an import. Returns `status=none` when there's no task, or after 7 days |
| `marketing/promotions/settings/update` | `number_of_coupons_allowed_at_checkout` is 1–5. More than 1 needs Enterprise. Returns `noop` if nothing changes |

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `marketing/promotions/archive` | R3 | Archive promotions (V3) | `handleArchive` in `lifecycle_tools.go` |
| `marketing/promotions/automatic/create` | R2 | Create an automatic promotion (V3) | `handleCreate` in `automatic_tools.go` |
| `marketing/promotions/automatic/delete` | R3 | Delete automatic promotions (V3) | `handleDelete` in `automatic_tools.go` |
| `marketing/promotions/automatic/get` | R0 | Get one automatic promotion (V3) | `handleGet` in `automatic_tools.go` |
| `marketing/promotions/automatic/list` | R0 | List automatic promotions (V3) | `handleList` in `automatic_tools.go` |
| `marketing/promotions/automatic/set_status` | R2 | Enable / disable an automatic promotion (V3) | `handleSetStatus` in `automatic_tools.go` |
| `marketing/promotions/automatic/update` | R2 | Update an automatic promotion (V3) | `handleUpdate` in `automatic_tools.go` |
| `marketing/promotions/coupon/codes/create_single` | R1 | Create one coupon code on a promotion (V3) | `handleCreateSingle` in `coupon_codes_tools.go` |
| `marketing/promotions/coupon/codes/delete` | R3 | Delete coupon codes by id (V3) | `handleDelete` in `coupon_codes_tools.go` |
| `marketing/promotions/coupon/codes/delete_by_code` | R3 | Delete a coupon code by its string (V3) | `handleDeleteByCode` in `coupon_codes_bulk_tools.go` |
| `marketing/promotions/coupon/codes/find` | R0 | Find a coupon code by its string across all promotions (V3) | `handleFind` in `coupon_codes_bulk_tools.go` |
| `marketing/promotions/coupon/codes/generate_bulk` | R2 | Generate a batch of coupon codes (V3) | `handleGenerateBulk` in `coupon_codes_tools.go` |
| `marketing/promotions/coupon/codes/import` | R2 | Import coupon codes from a CSV (V3) | `handleImport` in `coupon_codes_bulk_tools.go` |
| `marketing/promotions/coupon/codes/list` | R0 | List coupon codes for a promotion (V3) | `handleList` in `coupon_codes_tools.go` |
| `marketing/promotions/coupon/codes/reschedule` | R2 | Set or clear the validity window on coupon codes (V3) | `handleReschedule` in `coupon_codes_bulk_tools.go` |
| `marketing/promotions/coupon/create` | R2 | Create a coupon promotion (V3) | `handleCreate` in `coupon_tools.go` |
| `marketing/promotions/coupon/delete` | R3 | Delete coupon promotions (V3) | `handleDelete` in `coupon_tools.go` |
| `marketing/promotions/coupon/get` | R0 | Get one coupon promotion (V3) | `handleGet` in `coupon_tools.go` |
| `marketing/promotions/coupon/list` | R0 | List coupon promotions (V3) | `handleList` in `coupon_tools.go` |
| `marketing/promotions/coupon/set_status` | R2 | Enable / disable a coupon promotion (V3) | `handleSetStatus` in `coupon_tools.go` |
| `marketing/promotions/coupon/update` | R2 | Update a coupon promotion (V3) | `handleUpdate` in `coupon_tools.go` |
| `marketing/promotions/latest_task` | R0 | Get the store's latest promotion task (V3) | `handleLatestTask` in `lifecycle_tools.go` |
| `marketing/promotions/settings/get` | R0 | Get store-wide promotion settings (V3) | `handleGet` in `settings_tools.go` |
| `marketing/promotions/settings/update` | R2 | Update store-wide promotion settings (V3) | `handleUpdate` in `settings_tools.go` |
| `marketing/promotions/unarchive` | R2 | Unarchive promotions (V3) | `handleUnarchive` in `lifecycle_tools.go` |

### Arguments

- `marketing/promotions/archive`: `promotion_ids[]*`
- `marketing/promotions/automatic/create`: `promotion{}*`
- `marketing/promotions/automatic/delete`: `promotion_ids[]*`
- `marketing/promotions/automatic/get`: `promotion_id*`
- `marketing/promotions/automatic/list`: `channels[]`, `currency_code`, `direction`, `id`, `is_featured`, `limit`, `name`, `page`, `query`, `sort`, `status`
- `marketing/promotions/automatic/set_status`: `promotion_id*`, `status*`
- `marketing/promotions/automatic/update`: `promotion_id*`, `patch{}`, `rules_patch[]`
- `marketing/promotions/coupon/codes/create_single`: `code*`, `promotion_id*`, `max_uses`, `max_uses_per_customer`
- `marketing/promotions/coupon/codes/delete`: `code_ids[]*`, `promotion_id*`
- `marketing/promotions/coupon/codes/delete_by_code`: `code*`
- `marketing/promotions/coupon/codes/find`: `code*`
- `marketing/promotions/coupon/codes/generate_bulk`: `batch_size*`, `promotion_id*`, `code_length`, `delimiter`, `exclude_characters[]`, `max_uses`, `max_uses_per_customer`, `prefix`, `schedule{}`, `suffix`
- `marketing/promotions/coupon/codes/import`: `promotion_id*`, `csv`, `file_name`, `file_path`
- `marketing/promotions/coupon/codes/list`: `promotion_id*`, `after`, `before`, `code`, `limit`, `valid_from_min`, `valid_until_max`
- `marketing/promotions/coupon/codes/reschedule`: `code_ids[]*`, `promotion_id*`, `clear_schedule`, `schedule{}`
- `marketing/promotions/coupon/create`: `promotion{}*`
- `marketing/promotions/coupon/delete`: `promotion_ids[]*`, `delete_codes_first`
- `marketing/promotions/coupon/get`: `promotion_id*`
- `marketing/promotions/coupon/list`: `channels[]`, `code`, `currency_code`, `direction`, `id`, `limit`, `name`, `page`, `query`, `sort`, `status`
- `marketing/promotions/coupon/set_status`: `promotion_id*`, `status*`
- `marketing/promotions/coupon/update`: `promotion_id*`, `patch{}`, `rules_patch[]`
- `marketing/promotions/latest_task`: none
- `marketing/promotions/settings/get`: none
- `marketing/promotions/settings/update`: `number_of_coupons_allowed_at_checkout`, `promotions_applied_on_original_product_price`, `promotions_apply_on_products_with_custom_product_price`, `promotions_triggered_by_products_with_zero_product_price`
- `marketing/promotions/unarchive`: `promotion_ids[]*`
<!-- generated:end -->
