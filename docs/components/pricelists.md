# Price lists

Price lists, their records and assignments, cascading fallback layers, and a resolver that shows the price a shopper gets and which list it came from.

| | |
|---|---|
| **Handlers** | `internal/tools/catalog/pricelists_tools.go` (CRUD, records, assignments), `pricelists_layers.go`, `pricelists_records.go` (partial failures), `pricelists_records_batch.go` (cross-list), `pricelists_resolve.go` |
| **Client** | `internal/bigcommerce/pricelists.go`, `pricing.go` |
| **Tests** | `go test ./internal/tools/catalog -run PriceList`, `go test ./internal/bigcommerce -run PriceList`; live probes: `scripts/probe_pricelists*.go` |
| **OAuth scope** | `store_price_lists` |
| **API detail** | [Reference 6.6](../BC-API-Reference.md#66-price-lists), including verified layer and partial-failure behaviour |

## Rules that matter

- **Record writes are serial.** BigCommerce allows one records request per store at a time.
- **Record writes are not atomic.** Valid rows are saved even when others fail. The tools return `partial_success` or `failed`, with `failed[]` by row index (25 at most), so resend only those rows.
- **Layers go one level deep.** A list can have up to 5 fallback lists. A fallback's own layers are ignored.
- **Deleting a list silently strips it from any list that uses it as a layer.** The delete preview shows `used_as_layer_by`.

## Limits and behaviour

| Tool | Notes |
|---|---|
| `list`, `records/list`, `assignments/list` | Offset or cursor pagination. `page` together with a cursor is rejected |
| `catalog/pricelists/create`, `update` | `update` fetches, merges and PUTs. `layers`: omit to leave alone, `[]` to clear, non-empty to replace. The preview warns about inactive or nested layers, and when this list is a layer elsewhere |
| `catalog/pricelists/records/upsert` | Up to 1,000 rows, the API limit |
| `catalog/pricelists/records/upsert_cross_list` | Up to 1,000 rows across any number of lists, each row with its own `price_list_id`. The preview shows row counts per list and warns about unknown lists and duplicate rows |
| `catalog/pricelists/records/delete` | Needs `variant_ids` or `skus`. `currency` is optional. The API names `variant_id:in` and `sku:in` also work |
| `catalog/pricelists/resolve` | Needs `channel_id`, `currency_code` and up to 25 `variant_ids`. Reports `direct`, `layer` or `none` for each candidate list. The store's guest group is not applied |
| `catalog/pricelists/assignments/create_batch` | Up to 25 rows |
| `catalog/pricelists/assignments/upsert` | One `price_list_id` + `customer_group_id` + `channel_id` |
| `catalog/pricelists/assignments/delete` | Needs at least one filter |

## Tools

<!-- generated:begin (make docs) -->
| Tool | Tier | What it does | Handler |
|---|---|---|---|
| `catalog/pricelists/assignments/create_batch` | R2 | Create assignment batch | `handleCreatePriceListAssignments` in `pricelists_tools.go` |
| `catalog/pricelists/assignments/delete` | R2 | Delete assignments by filter | `handleDeletePriceListAssignments` in `pricelists_tools.go` |
| `catalog/pricelists/assignments/list` | R0 | List price list assignments | `handleListPriceListAssignments` in `pricelists_tools.go` |
| `catalog/pricelists/assignments/upsert` | R2 | Upsert one assignment | `handleUpsertPriceListAssignment` in `pricelists_tools.go` |
| `catalog/pricelists/create` | R1 | Create a price list | `handleCreatePriceList` in `pricelists_tools.go` |
| `catalog/pricelists/delete` | R3 | Delete a price list | `handleDeletePriceList` in `pricelists_tools.go` |
| `catalog/pricelists/get` | R0 | Get one price list | `handleGetPriceList` in `pricelists_tools.go` |
| `catalog/pricelists/list` | R0 | List price lists | `handleListPriceLists` in `pricelists_tools.go` |
| `catalog/pricelists/records/delete` | R2 | Delete records in one price list | `handleDeletePriceListRecords` in `pricelists_tools.go` |
| `catalog/pricelists/records/list` | R0 | List records in one price list | `handleListPriceListRecords` in `pricelists_tools.go` |
| `catalog/pricelists/records/upsert` | R2 | Upsert records in one price list | `handleUpsertPriceListRecords` in `pricelists_tools.go` |
| `catalog/pricelists/records/upsert_cross_list` | R2 | Upsert records across several price lists in one call | `handleUpsertPriceListRecordsCrossList` in `pricelists_records_batch.go` |
| `catalog/pricelists/resolve` | R0 | Show the price shoppers resolve for variants in a channel/group/currency, and which price list or layer supplied it | `handleResolvePrices` in `pricelists_resolve.go` |
| `catalog/pricelists/update` | R2 | Update a price list | `handleUpdatePriceList` in `pricelists_tools.go` |

### Arguments

- `catalog/pricelists/assignments/create_batch`: `assignments[]*`
- `catalog/pricelists/assignments/delete`: `channel_id`, `channel_ids[]`, `customer_group_id`, `id`, `price_list_id`
- `catalog/pricelists/assignments/list`: `after`, `before`, `channel_id`, `channel_ids[]`, `customer_group_id`, `customer_group_ids[]`, `id`, `ids[]`, `limit`, `page`, `price_list_id`, `price_list_ids[]`
- `catalog/pricelists/assignments/upsert`: `channel_id*`, `customer_group_id*`, `price_list_id*`
- `catalog/pricelists/create`: `name*`, `active`, `layers[]`
- `catalog/pricelists/delete`: `price_list_id*`
- `catalog/pricelists/get`: `price_list_id*`
- `catalog/pricelists/list`: `after`, `before`, `date_created`, `date_created_max`, `date_created_min`, `date_modified`, `date_modified_max`, `date_modified_min`, `id`, `ids[]`, `limit`, `name`, `name_like`, `page`
- `catalog/pricelists/records/delete`: `price_list_id*`, `currency`, `skus[]`, `variant_ids[]`
- `catalog/pricelists/records/list`: `price_list_id*`, `after`, `before`, `currencies[]`, `currency`, `include[]`, `limit`, `page`, `product_ids[]`, `sku`, `skus[]`, `variant_ids[]`
- `catalog/pricelists/records/upsert`: `price_list_id*`, `records[]*`
- `catalog/pricelists/records/upsert_cross_list`: `records[]*`
- `catalog/pricelists/resolve`: `channel_id*`, `currency_code*`, `variant_ids[]*`, `customer_group_id`
- `catalog/pricelists/update`: `price_list_id*`, `active`, `layers[]`, `name`
<!-- generated:end -->
