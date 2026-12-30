package bigcommerce

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// MaxPricingItems caps variants per POST /v3/pricing/products call made by
// this client. The tool layer enforces the same limit.
const MaxPricingItems = 25

// PricingItem identifies one product/variant to price.
type PricingItem struct {
	ProductID int `json:"product_id"`
	VariantID int `json:"variant_id,omitempty"`
}

// PricingProductsRequest is the payload for POST /v3/pricing/products.
// CustomerGroupID and ChannelID are omitted when zero (guest shopper /
// API-default channel).
type PricingProductsRequest struct {
	ChannelID       int           `json:"channel_id,omitempty"`
	CustomerGroupID int           `json:"customer_group_id,omitempty"`
	CurrencyCode    string        `json:"currency_code"`
	Items           []PricingItem `json:"items"`
}

// PricingPrice is one price in the Pricing API's multi-tax representation.
type PricingPrice struct {
	AsEntered        float64 `json:"as_entered"`
	EnteredInclusive bool    `json:"entered_inclusive"`
	TaxExclusive     float64 `json:"tax_exclusive"`
	TaxInclusive     float64 `json:"tax_inclusive"`
}

// PricingProduct is one priced item from POST /v3/pricing/products.
// The Pricing API does not report which price list supplied a price.
type PricingProduct struct {
	ProductID              int             `json:"product_id"`
	VariantID              int             `json:"variant_id"`
	Price                  *PricingPrice   `json:"price"`
	CalculatedPrice        *PricingPrice   `json:"calculated_price"`
	SalePrice              *PricingPrice   `json:"sale_price"`
	RetailPrice            *PricingPrice   `json:"retail_price"`
	MinimumAdvertisedPrice *PricingPrice   `json:"minimum_advertised_price"`
	BulkPricing            json.RawMessage `json:"bulk_pricing,omitempty"`
}

type pricingProductsEnvelope struct {
	Data []PricingProduct `json:"data"`
}

// GetPricingProducts returns storefront-resolved prices for the given context
// via POST /v3/pricing/products. It is a calculation endpoint and does not
// modify any store data.
func (c *Client) GetPricingProducts(ctx context.Context, req PricingProductsRequest) ([]PricingProduct, error) {
	if strings.TrimSpace(req.CurrencyCode) == "" {
		return nil, fmt.Errorf("currency_code is required")
	}
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("at least one item is required")
	}
	if len(req.Items) > MaxPricingItems {
		return nil, fmt.Errorf("at most %d items per pricing request", MaxPricingItems)
	}
	body, err := c.Post(withReplaySafe(ctx, true), "pricing/products", req)
	if err != nil {
		return nil, fmt.Errorf("get pricing products: %w", err)
	}
	var env pricingProductsEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("parse pricing products response: %w", err)
	}
	return env.Data, nil
}
