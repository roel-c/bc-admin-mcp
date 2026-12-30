# Multi-storefront (MSF) guide

How this server handles stores with more than one storefront. BigCommerce's API says **channel** where merchants say **storefront**. A storefront is a channel with `type: "storefront"`.

For individual tools, open the component page: [Channels and MSF](./components/channels.md) or [Localization](./components/localization.md).

## Where channels matter

| Area | How to target a storefront | Page |
|---|---|---|
| Find channels | `catalog/channels/list` with `active_only: true` | [Channels](./components/channels.md) |
| Sell a product on a channel | `catalog/products/channel_assignments/*`, or `channel_ids` on product create and update | [Channels](./components/channels.md) |
| Change how it appears there | `catalog/channels/listings/*` | [Channels](./components/channels.md) |
| Diagnose visibility | `catalog/products/channel_summary` | [Channels](./components/channels.md) |
| Search products by channel | `catalog/products/search` with `channel_ids` | [Products](./components/products.md) |
| Categories | `channel_id` on `catalog/categories/list`, `create` and `bulk_create` | [Categories](./components/categories.md) |
| Languages and translations | `catalog/localization/*` | [Localization](./components/localization.md) |
| Customers | `origin_channel_id` and `channel_ids` | [Customers](./components/customers.md) |
| B2B companies and users | `channel_ids` on every create, checked by the server | [B2B companies](./components/b2b-companies.md#storefront-access-on-multi-storefront-stores) |
| Carts | `channel_id` | [Carts](./components/carts.md) |

Not sure whether you need an assignment or a listing? See [Assignments vs listings](./components/channels.md#assignments-vs-listings).

## Is this store multi-storefront?

There is **no single documented flag** that states "multi-storefront is on." Infer from channel and catalog shape:

| Signal | API | Interpretation |
|--------|-----|----------------|
| Multiple active storefront channels | `GET /v3/channels` | Filter `type == storefront` and `status` in active lifecycle. >1 active storefront ⇒ MSF matters. |
| Multiple category trees | `GET /v3/catalog/trees` | Multiple trees or distinct `channel_id` values ⇒ channel-scoped navigation is in use. |
| Product listings per channel | `GET /v3/channels/{id}/listings` | Presence of listing records supports "listed on storefront A but not B." |

Every store has at least **channel id 1** (default Stencil storefront). Counting ≥2 storefront channels is the strongest signal.

`catalog/channels/list` does the first check for you and returns `multi_storefront_likely`.

## How `channel_ids` works on product writes

BigCommerce's product API has no channels field. When you pass `channel_ids` to `catalog/products/create` or `catalog/products/update`, the server writes the product, then the channel assignments:

- It only adds assignments. It never removes them.
- It skips assignments if any product write failed, and returns `partial_success`.
- It allows up to 500 product × channel pairs.

It doesn't create listings. Marketplace channels that need a listing state also need `catalog/channels/listings/create`.

## Creating test data

Ask which storefront to use first. Don't assume channel 1, or the channel used last time. Then use the same channel for categories, products, customers, carts and B2B accounts. The [surface check](./SURFACE-CHECK.md) spells this out step by step.

## Before adding a new channel tool

1. Call `GET /v3/channels` with production token; record `type`, `status`, `id` for storefront rows.
2. Call `GET /v3/catalog/trees` unfiltered and with `channel_id:in=` for each storefront id; compare tree IDs.
3. Call `GET /v3/catalog/products/channel-assignments` with a small `product_id:in` sample; confirm filter syntax.
4. Confirm token includes the required scopes; note failures for docs.
5. Re-read OpenAPI for `/v3/channels/{id}/listings` vs catalog channel-assignments for your target workflow.

## Not covered

- Creating listings as part of a channel assignment.
- A default channel setting. Tools don't assume one.
- Modifier and image localization overrides.

## References

- [API reference 6.12](./BC-API-Reference.md#612-channels--multi-storefront-msf) and [6.22](./BC-API-Reference.md#622-graphql-apis)
- [Channels API](https://developer.bigcommerce.com/api-reference/store-management/channels-api)
- [Product channel assignments](https://developer.bigcommerce.com/docs/rest-catalog/products/channel-assignments)
- [MSF API guide](https://docs.bigcommerce.com/developer/docs/admin/multi-storefront/api-guide)
- [MSF International Enhancements](https://docs.bigcommerce.com/developer/docs/admin/multi-storefront/msf-international-enhancements/overview)
- [Translations overview](https://docs.bigcommerce.com/developer/docs/admin/store-configuration/translations/overview.md)
