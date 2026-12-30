# Customers

Customer accounts and everything attached to them: groups, addresses, attributes, metafields, consent, settings, stored payment instruments, segments and shopper profiles.

| | |
|---|---|
| **Handlers** | `internal/tools/customers/`: `customer_records.go`, `groups.go`, and one `*_tools.go` file per sub-resource |
| **Client** | `internal/bigcommerce/customers.go`, `customer_groups.go` (V2), `customer_attributes.go`, `customer_settings_consent.go`, `segments.go` |
| **Tests** | `go test ./internal/tools/customers`, `go test ./internal/bigcommerce -run CustomerGroup` |
| **OAuth scopes** | `store_v2_customers` covers records, groups and segments. Stored instruments need `store_stored_payment_instruments` (or its `_read_only` form) |
| **API detail** | [Reference 6.9](../BC-API-Reference.md#69-customers), [6.10](../BC-API-Reference.md#610-customer-segmentation) |

## Extra gates on sensitive tools

| Tool | Gate, on top of `confirmed=true` |
|---|---|
| `customers/create`, `customers/update` | `new_password` also needs `set_password=true` |
| `customers/settings/channel/update` | Changing `allow_global_logins` also needs `confirm_allow_global_logins=true`, because it shares logins across storefronts |
| `customers/stored_instruments/list` | Always needs `acknowledge_stored_instruments=true`. Tokens are redacted unless `include_sensitive_token_data=true` and `confirmed=true` |
| `customers/credentials/validate` | Rate limited by BigCommerce. The preview masks the email, and the password is never returned |

## Limits and behaviour

**Records and addresses**
- Lists need a real filter or `list_all=true`.
- Create and update take up to 10 customers. `origin_channel_id` and `channel_ids` tie an account to specific storefronts.
- `customers/delete` takes up to 50 IDs. `customers/assign_group` takes up to 100, sent in PUTs of 10, and `group_id` 0 clears the group.
- Address writes take up to 25 rows, deletes up to 50. BigCommerce wants the **full state name** ("Texas"). "TX" returns 422.

**Groups** (V2 API)
- Sending `discount_rules` replaces the whole set. A `price_list` rule can't be mixed with other types: the price list rule wins, the rest are dropped, and the tool returns `warnings`.
- Listing stops after 50 pages or `BC_MAX_TOTAL_RECORDS`.
- Deleting a group unassigns all its members.

**Attributes**
- Up to 10 definitions per write. `type` is `string`, `number` or `date`, and can't change later: only the name can.
- **Deleting a definition deletes its value on every customer.** Deletes take up to 50 IDs.
- Values are upserted by customer + attribute, up to 10 rows. BigCommerce converts each value to the attribute's type.
- `customers/attribute_values/list` needs a filter or `list_all=true`.

**Metafields**
- `set` defaults to `app_only`, which the storefront can't read.
- Bulk tools take up to 50 customers, one request each. `bulk_delete` skips customers without that metafield.

**Settings and consent**
- Settings updates merge your `settings` into the current ones, then PUT. The preview shows the merged result.
- Consent updates preview the current state next to `would_apply`.

**Segments and shopper profiles** (**Enterprise only**: other plans get 403)
- A store can have 1,000 segments. Create and update take up to 10 rows, delete up to 40. Deleting a segment keeps its shopper profiles.
- `customers/segments/shoppers/list` needs the full `store_v2_customers` scope even though it only reads.
- `customers/segments/shoppers/add` takes up to 50 `shopper_profile_ids` or `customer_ids`. Customers without a profile come back in `missing_shopper_profiles`. `remove` takes up to 40.
- Each customer has at most one profile, so creating a duplicate returns 409. Create takes up to 50 rows.
- Deleting a profile (up to 40) also removes it from every segment. The customer record is untouched.
- `customers/shopper_profiles/list` can't filter by ID or customer. To map customers to profiles, BigCommerce offers `GET /v3/customers?include=shopper_profile_id`.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `customers/addresses/create` | R1 | Create customer address(es) (V3) | `handleCreate` in `customer_addresses_tools.go` |
| `customers/addresses/delete` | R3 | Delete customer address(es) by ID (V3) | `handleDelete` in `customer_addresses_tools.go` |
| `customers/addresses/list` | R0 | List customer addresses (V3) | `handleList` in `customer_addresses_tools.go` |
| `customers/addresses/update` | R1 | Update customer address(es) (V3) | `handleUpdate` in `customer_addresses_tools.go` |
| `customers/assign_group` | R2 | Assign many customers to a customer group (V3) | `handleAssignGroup` in `customer_records.go` |
| `customers/attribute_values/delete` | R2 | Delete customer attribute values by id (V3) | `handleDelete` in `attribute_values_tools.go` |
| `customers/attribute_values/list` | R0 | List stored customer attribute values (V3) | `handleList` in `attribute_values_tools.go` |
| `customers/attribute_values/upsert` | R1 | Set or replace customer attribute values (V3) | `handleUpsert` in `attribute_values_tools.go` |
| `customers/attributes/create` | R1 | Create customer attribute definitions (V3) | `handleCreate` in `attributes_tools.go` |
| `customers/attributes/delete` | R3 | Delete customer attribute definitions (V3) | `handleDelete` in `attributes_tools.go` |
| `customers/attributes/list` | R0 | List customer attribute definitions (V3) | `handleList` in `attributes_tools.go` |
| `customers/attributes/update` | R1 | Rename customer attribute definitions (V3) | `handleUpdate` in `attributes_tools.go` |
| `customers/consent/get` | R0 | Get a customer cookie/consent preferences (V3) | `handleGet` in `customer_consent_tools.go` |
| `customers/consent/update` | R1 | Update a customer cookie/consent preferences (V3) | `handleUpdate` in `customer_consent_tools.go` |
| `customers/create` | R2 | Create one or more customers (V3) | `handleCreate` in `customer_records.go` |
| `customers/credentials/validate` | R2 | Check whether an email/password pair is valid for login (V3) | `handleValidate` in `customer_validate_credentials_tools.go` |
| `customers/delete` | R3 | Delete customers by ID (V3) | `handleDelete` in `customer_records.go` |
| `customers/get` | R0 | Get one customer by ID (V3) | `handleGet` in `customer_records.go` |
| `customers/groups/count` | R0 | Get the total count of customer groups | `handleCount` in `groups.go` |
| `customers/groups/create` | R1 | Create a new customer group | `handleCreate` in `groups.go` |
| `customers/groups/delete` | R3 | Delete a customer group (irreversible) | `handleDelete` in `groups.go` |
| `customers/groups/get` | R0 | Get a single customer group by ID | `handleGet` in `groups.go` |
| `customers/groups/list` | R0 | List or search customer groups | `handleList` in `groups.go` |
| `customers/groups/update` | R1 | Update an existing customer group | `handleUpdate` in `groups.go` |
| `customers/list` | R0 | List or search store customers (V3) | `handleList` in `customer_records.go` |
| `customers/metafields/bulk_delete` | R1 | Delete a metafield (namespace+key) from many customers | `handleBulkDelete` in `metafields_tools.go` |
| `customers/metafields/bulk_set` | R1 | Set the same metafield (namespace+key+value) on many customers | `handleBulkSet` in `metafields_tools.go` |
| `customers/metafields/delete` | R1 | Delete one customer metafield (V3) | `handleDelete` in `metafields_tools.go` |
| `customers/metafields/list` | R0 | List customer metafields (V3) | `handleList` in `metafields_tools.go` |
| `customers/metafields/set` | R1 | Create or update one customer metafield (upsert by namespace+key) | `handleSet` in `metafields_tools.go` |
| `customers/segments/create` | R1 | Create one or more customer segments (V3) | `handleCreate` in `segments_tools.go` |
| `customers/segments/delete` | R3 | Delete customer segments (V3) | `handleDelete` in `segments_tools.go` |
| `customers/segments/get` | R0 | Get one segment by ID (V3) | `handleGet` in `segments_tools.go` |
| `customers/segments/list` | R0 | List customer segments (V3) | `handleList` in `segments_tools.go` |
| `customers/segments/shoppers/add` | R1 | Add shopper profiles to a segment (V3) | `handleShoppersAdd` in `segments_tools.go` |
| `customers/segments/shoppers/list` | R0 | List shopper profiles in a segment (V3) | `handleShoppersList` in `segments_tools.go` |
| `customers/segments/shoppers/remove` | R1 | Remove shopper profiles from a segment (V3) | `handleShoppersRemove` in `segments_tools.go` |
| `customers/segments/update` | R1 | Update one or more customer segments (V3) | `handleUpdate` in `segments_tools.go` |
| `customers/settings/channel/get` | R0 | Get customer settings for one sales channel (V3) | `handleChannelGet` in `customer_settings_tools.go` |
| `customers/settings/channel/update` | R2 | Update customer settings for one sales channel (V3) | `handleChannelUpdate` in `customer_settings_tools.go` |
| `customers/settings/global/get` | R0 | Get global customer settings (V3) | `handleGlobalGet` in `customer_settings_tools.go` |
| `customers/settings/global/update` | R2 | Update global customer settings (V3) | `handleGlobalUpdate` in `customer_settings_tools.go` |
| `customers/shopper_profiles/create` | R1 | Create shopper profiles for customers (V3) | `handleCreate` in `shopper_profiles_tools.go` |
| `customers/shopper_profiles/delete` | R2 | Delete shopper profiles (V3) | `handleDelete` in `shopper_profiles_tools.go` |
| `customers/shopper_profiles/list` | R0 | List shopper profiles (V3) | `handleList` in `shopper_profiles_tools.go` |
| `customers/shopper_profiles/list_segments` | R0 | List segments for a shopper profile (V3) | `handleListSegments` in `shopper_profiles_tools.go` |
| `customers/stored_instruments/list` | R0 | List stored payment instruments for a customer (V3) | `handleList` in `customer_stored_instruments_tools.go` |
| `customers/update` | R2 | Update one or more customers (V3) | `handleUpdate` in `customer_records.go` |

### Arguments

- `customers/addresses/create`: `address_batch[]*`
- `customers/addresses/delete`: `address_ids[]*`
- `customers/addresses/list`: `address_ids[]`, `company_in`, `customer_id`, `include`, `limit`, `list_all`, `name_in`, `page`
- `customers/addresses/update`: `address_batch[]*`
- `customers/assign_group`: `customer_ids[]*`, `group_id*`
- `customers/attribute_values/delete`: `value_ids[]*`
- `customers/attribute_values/list`: `attribute_ids[]`, `attribute_value`, `attribute_value_in`, `customer_ids[]`, `limit`, `list_all`, `page`
- `customers/attribute_values/upsert`: `value_batch[]*`
- `customers/attributes/create`: `attribute_batch[]`, `name`, `type`
- `customers/attributes/delete`: `attribute_ids[]*`
- `customers/attributes/list`: `attribute_ids[]`, `limit`, `list_all`, `name`, `name_like`, `page`
- `customers/attributes/update`: `attribute_batch[]*`
- `customers/consent/get`: `customer_id*`
- `customers/consent/update`: `customer_id*`, `allow[]`, `deny[]`
- `customers/create`: `channel_ids[]`, `company`, `customer_batch[]`, `customer_group_id`, `email`, `first_name`, `force_password_reset`, `last_name`, `new_password`, `origin_channel_id`, `phone`, `set_password`
- `customers/credentials/validate`: `email*`, `password*`, `channel_id`
- `customers/delete`: `customer_ids[]*`
- `customers/get`: `customer_id*`, `include`
- `customers/groups/count`: none
- `customers/groups/create`: `name*`, `category_access_categories[]`, `category_access_type`, `discount_rules[]`, `is_default`, `is_group_for_guests`
- `customers/groups/delete`: `group_id*`
- `customers/groups/get`: `group_id*`
- `customers/groups/list`: `date_created`, `date_created_max`, `date_created_min`, `date_modified`, `date_modified_max`, `date_modified_min`, `is_default`, `is_group_for_guests`, `list_all`, `name`, `name_like`
- `customers/groups/update`: `group_id*`, `category_access_categories[]`, `category_access_type`, `discount_rules[]`, `is_default`, `is_group_for_guests`, `name`
- `customers/list`: `after`, `before`, `company_in`, `customer_group_id_in`, `customer_ids[]`, `date_created`, `date_created_max`, `date_created_min`, `date_modified`, `date_modified_max`, `date_modified_min`, `email_in`, `include`, `limit`, `list_all`, `name_in`, `name_like`, `page`, `phone_in`, `registration_ip_in`, `sort`
- `customers/metafields/bulk_delete`: `customer_ids[]*`, `key*`, `namespace*`
- `customers/metafields/bulk_set`: `customer_ids[]*`, `key*`, `namespace*`, `value*`, `description`, `permission_set`
- `customers/metafields/delete`: `customer_id*`, `key`, `metafield_id`, `namespace`
- `customers/metafields/list`: `customer_id`, `customer_ids[]`, `key`, `key_in`, `limit`, `list_all`, `namespace`, `namespace_in`, `namespace_like`, `page`
- `customers/metafields/set`: `customer_id*`, `key*`, `namespace*`, `value*`, `description`, `permission_set`
- `customers/segments/create`: `description`, `name`, `segments_batch[]`
- `customers/segments/delete`: `segment_ids[]*`
- `customers/segments/get`: `segment_id*`
- `customers/segments/list`: `limit`, `page`, `segment_ids[]`
- `customers/segments/shoppers/add`: `segment_id*`, `customer_ids[]`, `shopper_profile_ids[]`
- `customers/segments/shoppers/list`: `segment_id*`
- `customers/segments/shoppers/remove`: `segment_id*`, `shopper_profile_ids[]*`
- `customers/segments/update`: `segments_batch[]*`
- `customers/settings/channel/get`: `channel_id*`
- `customers/settings/channel/update`: `channel_id*`, `settings{}*`, `confirm_allow_global_logins`
- `customers/settings/global/get`: none
- `customers/settings/global/update`: `settings{}*`
- `customers/shopper_profiles/create`: `customer_ids[]`, `profiles_batch[]`
- `customers/shopper_profiles/delete`: `shopper_profile_ids[]*`
- `customers/shopper_profiles/list`: `limit`, `page`
- `customers/shopper_profiles/list_segments`: `shopper_profile_id*`
- `customers/stored_instruments/list`: `customer_id*`, `acknowledge_stored_instruments`, `include_sensitive_token_data`
- `customers/update`: `customer_batch[]*`, `set_password`
<!-- generated:end -->
