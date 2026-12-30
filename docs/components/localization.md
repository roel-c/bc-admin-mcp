# Localization

Channel locales, per-storefront product overrides and catalog translations. This is the only domain that uses BigCommerce's **GraphQL Admin API**.

| | |
|---|---|
| **Handlers** | `internal/tools/catalog/localization_*.go` |
| **Client** | `internal/bigcommerce/localization_*.go`, `graphql.go` (`DoGraphQL` and global ID helpers) |
| **Tests** | `go test ./internal/tools/catalog -run Localization`, `go test ./internal/bigcommerce -run GraphQL` |
| **Access** | GraphQL Admin with catalog and channel access. Translations also need the **Store Translations** scope. Overrides need International Enhancements enabled on the store |
| **API detail** | [Reference 6.22](../BC-API-Reference.md#622-graphql-apis) |

## Which tool to use

| Goal | Tools |
|---|---|
| Turn a language on for a storefront | `catalog/localization/locales/*` |
| Change what one product shows on one channel and locale | `catalog/localization/overrides/*` |
| Relabel its dropdown options, or its custom fields | `catalog/localization/overrides/options/*`, `catalog/localization/overrides/custom_fields/*` |
| Translate products, categories, brands, options or custom fields in bulk | `catalog/localization/translations/*` |

## Limits and behaviour

- **Locales:** 5 per channel. Status is `ACTIVE` or `INACTIVE`. The default locale can't be deleted. `include_supported` also lists the locale codes the platform accepts.
- **Overrides:** identified by `product_id` + `channel_id` + `locale`. `remove` clears whole groups: `basic`, `seo`, `url`, `storefront`, `preorder`, `featured`. One `set` call can run several mutations server-side.
- **Custom-field overrides:** global values don't change. `remove` clears `NAME`, `VALUE` or `IS_VISIBLE`.
- **Translations:** non-default locales only. Lists return up to 50 per page. Update and delete take up to 20 entities per call.
- There is no raw GraphQL tool, on purpose. Callers pass numeric IDs, and the server builds the global IDs and documents.
- **Not covered:** modifier and image overrides, and shipping, tax, payment and checkout translations.

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `catalog/localization/locales/add` | R1 | Add a locale to a channel (preview → confirm) | `handleAdd` in `localization_locales.go` |
| `catalog/localization/locales/delete` | R2 | Delete a non-default channel locale (preview → confirm) | `handleDelete` in `localization_locales.go` |
| `catalog/localization/locales/list` | R0 | List locales for a sales channel (optional platform-supported codes) | `handleList` in `localization_locales.go` |
| `catalog/localization/locales/update` | R1 | Update a channel locale status or default flag (preview → confirm) | `handleUpdate` in `localization_locales.go` |
| `catalog/localization/overrides/custom_fields/get` | R0 | Get product custom-field locale overlays | `handleGet` in `localization_custom_field_overrides.go` |
| `catalog/localization/overrides/custom_fields/remove` | R1 | Remove custom-field locale overlays (preview → confirm) | `handleRemove` in `localization_custom_field_overrides.go` |
| `catalog/localization/overrides/custom_fields/set` | R1 | Set custom-field locale overlays (preview → confirm) | `handleSet` in `localization_custom_field_overrides.go` |
| `catalog/localization/overrides/get` | R0 | Get product locale/channel overrides for a PDP context | `handleGet` in `localization_overrides.go` |
| `catalog/localization/overrides/options/get` | R0 | Get product variant-option locale overlays | `handleGet` in `localization_option_overrides.go` |
| `catalog/localization/overrides/options/remove` | R1 | Remove variant-option locale overlays (preview → confirm) | `handleRemove` in `localization_option_overrides.go` |
| `catalog/localization/overrides/options/set` | R1 | Set variant-option locale overlays (preview → confirm) | `handleSet` in `localization_option_overrides.go` |
| `catalog/localization/overrides/remove` | R1 | Remove product locale/channel override groups (preview → confirm) | `handleRemove` in `localization_overrides.go` |
| `catalog/localization/overrides/set` | R1 | Set product locale/channel PDP overrides (preview → confirm) | `handleSet` in `localization_overrides.go` |
| `catalog/localization/translations/delete` | R1 | Delete catalog field translations (preview → confirm) | `handleDelete` in `localization_translations.go` |
| `catalog/localization/translations/list` | R0 | List catalog translations for a channel locale | `handleList` in `localization_translations.go` |
| `catalog/localization/translations/update` | R1 | Upsert catalog field translations (preview → confirm) | `handleUpdate` in `localization_translations.go` |

### Arguments

- `catalog/localization/locales/add`: `channel_id*`, `code*`, `status`
- `catalog/localization/locales/delete`: `channel_id*`, `code*`
- `catalog/localization/locales/list`: `channel_id*`, `include_supported`
- `catalog/localization/locales/update`: `channel_id*`, `code*`, `is_default`, `status`
- `catalog/localization/overrides/custom_fields/get`: `channel_id*`, `locale*`, `product_id*`
- `catalog/localization/overrides/custom_fields/remove`: `channel_id*`, `locale*`, `product_id*`, `attributes[]`, `custom_field_ids[]`, `custom_field_numeric_ids[]`
- `catalog/localization/overrides/custom_fields/set`: `channel_id*`, `locale*`, `product_id*`, `fields[]`
- `catalog/localization/overrides/get`: `channel_id*`, `locale*`, `product_id*`
- `catalog/localization/overrides/options/get`: `channel_id*`, `locale*`, `product_id*`
- `catalog/localization/overrides/options/remove`: `channel_id*`, `locale*`, `product_id*`, `option_ids[]`, `option_numeric_ids[]`
- `catalog/localization/overrides/options/set`: `channel_id*`, `locale*`, `product_id*`, `options[]`
- `catalog/localization/overrides/remove`: `channel_id*`, `locale*`, `product_id*`, `groups[]`
- `catalog/localization/overrides/set`: `channel_id*`, `locale*`, `product_id*`, `availability`, `description`, `is_featured`, `meta_description`, `name`, `page_title`, `preorder_message`, `search_keywords`, `url_path`, `warranty`
- `catalog/localization/translations/delete`: `channel_id*`, `locale*`, `resource_type*`, `resources[]`
- `catalog/localization/translations/list`: `channel_id*`, `locale*`, `resource_type*`, `after`, `limit`, `resource_ids[]`, `resource_numeric_ids[]`
- `catalog/localization/translations/update`: `channel_id*`, `locale*`, `resource_type*`, `entities[]`
<!-- generated:end -->
