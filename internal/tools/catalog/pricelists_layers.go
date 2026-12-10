package catalog

import (
	"context"
	"fmt"
	"slices"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
)

// parsePriceListLayers reads the optional "layers" argument.
//
// present reports whether the key was supplied at all, so callers can keep the
// three update states apart: omitted (no change), [] (remove all) and a
// non-empty array (replace the whole set). An explicit null is rejected rather
// than treated as either of those, because the API would silently clear the
// layers. Items may be {"price_list_id": n} objects or bare numbers.
//
// selfID is the price list being updated (0 on create); a list cannot layer
// itself.
func parsePriceListLayers(args map[string]any, selfID int) (layers []bigcommerce.PriceListLayer, present bool, err error) {
	raw, ok := args["layers"]
	if !ok {
		return nil, false, nil
	}
	if raw == nil {
		return nil, true, fmt.Errorf("layers must not be null: pass [] to remove all layers, or omit layers to leave them unchanged")
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil, true, fmt.Errorf("layers must be an array of {price_list_id} objects")
	}
	if len(arr) > bigcommerce.MaxPriceListLayers {
		return nil, true, fmt.Errorf("layers: at most %d layers are allowed, got %d", bigcommerce.MaxPriceListLayers, len(arr))
	}

	layers = make([]bigcommerce.PriceListLayer, 0, len(arr))
	seen := make(map[int]bool, len(arr))
	for i, item := range arr {
		path := fmt.Sprintf("layers[%d]", i)
		var idRaw any
		switch v := item.(type) {
		case map[string]any:
			r, has := v["price_list_id"]
			if !has {
				return nil, true, fmt.Errorf("%s.price_list_id is required", path)
			}
			idRaw = r
			path += ".price_list_id"
		default:
			idRaw = item
		}
		id, err := numericPositiveInt(idRaw, path)
		if err != nil {
			return nil, true, err
		}
		if id == selfID {
			return nil, true, fmt.Errorf("%s: price list %d cannot be a layer of itself", path, id)
		}
		if seen[id] {
			return nil, true, fmt.Errorf("%s: duplicate price list id %d", path, id)
		}
		seen[id] = true
		layers = append(layers, bigcommerce.PriceListLayer{PriceListID: id})
	}
	return layers, true, nil
}

func layerIDs(layers []bigcommerce.PriceListLayer) []int {
	ids := make([]int, 0, len(layers))
	for _, l := range layers {
		ids = append(ids, l.PriceListID)
	}
	return ids
}

// describeLayers looks up the referenced lists, in layer order, and returns
// per-layer details plus human-readable warnings. It returns an error only
// when a referenced list does not exist (the API would reject that anyway; this
// gives the error before a confirmation round-trip). A failed lookup is
// reported as a warning so a transient read error never blocks the preview.
func (p *PriceLists) describeLayers(ctx context.Context, layers []bigcommerce.PriceListLayer) (details []map[string]any, warnings []string, err error) {
	if len(layers) == 0 {
		return []map[string]any{}, nil, nil
	}
	rows, lookupErr := p.bc.ListPriceLists(ctx, bigcommerce.PriceListListParams{IDs: layerIDs(layers)})
	if lookupErr != nil {
		return nil, []string{fmt.Sprintf("could not verify layer price lists: %v", lookupErr)}, nil
	}
	return describeLayersFrom(rows, layers)
}

// describeLayersFrom is describeLayers over lists already fetched (any superset
// of the layers), so a caller that also needs every list makes one request.
func describeLayersFrom(rows []bigcommerce.PriceList, layers []bigcommerce.PriceListLayer) (details []map[string]any, warnings []string, err error) {
	if len(layers) == 0 {
		return []map[string]any{}, nil, nil
	}
	byID := make(map[int]bigcommerce.PriceList, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}

	var missing []int
	details = make([]map[string]any, 0, len(layers))
	for pos, l := range layers {
		row, ok := byID[l.PriceListID]
		if !ok {
			missing = append(missing, l.PriceListID)
			continue
		}
		details = append(details, map[string]any{
			"position":      pos + 1,
			"price_list_id": row.ID,
			"name":          row.Name,
			"active":        row.Active,
		})
		if !row.Active {
			warnings = append(warnings, fmt.Sprintf(
				"layer %d (%q) is inactive: it is kept but skipped during price resolution", row.ID, row.Name))
		}
		if len(row.Layers) > 0 {
			warnings = append(warnings, fmt.Sprintf(
				"layer %d (%q) has its own layers, but nested layers are NOT evaluated: only the primary list's direct layers are used, so that list's own layers are ignored", row.ID, row.Name))
		}
	}
	if len(missing) > 0 {
		return nil, nil, fmt.Errorf("layers: price list(s) not found: %v", missing)
	}
	return details, warnings, nil
}

// layerDiff summarises how a replacement changes the layer set.
func layerDiff(before, after []bigcommerce.PriceListLayer) map[string]any {
	b, a := layerIDs(before), layerIDs(after)
	var added, removed []int
	for _, id := range a {
		if !slices.Contains(b, id) {
			added = append(added, id)
		}
	}
	for _, id := range b {
		if !slices.Contains(a, id) {
			removed = append(removed, id)
		}
	}
	unchanged := slices.Equal(a, b)
	return map[string]any{
		"before":    b,
		"after":     a,
		"added":     orEmpty(added),
		"removed":   orEmpty(removed),
		"reordered": !unchanged && len(added) == 0 && len(removed) == 0,
		"unchanged": unchanged,
	}
}

func orEmpty(ids []int) []int {
	if ids == nil {
		return []int{}
	}
	return ids
}

// priceListsUsingAsLayer returns the other price lists that reference id as a
// layer. BigCommerce only exposes layers on the primary list, so this scans
// every list.
func (p *PriceLists) priceListsUsingAsLayer(ctx context.Context, id int) ([]bigcommerce.PriceList, error) {
	all, err := p.bc.ListPriceLists(ctx, bigcommerce.PriceListListParams{})
	if err != nil {
		return nil, err
	}
	return layerUsers(all, id), nil
}

// layerUsers returns the lists in all, other than id itself, that use id as a layer.
func layerUsers(all []bigcommerce.PriceList, id int) []bigcommerce.PriceList {
	var users []bigcommerce.PriceList
	for _, pl := range all {
		if pl.ID == id {
			continue
		}
		for _, l := range pl.Layers {
			if l.PriceListID == id {
				users = append(users, pl)
				break
			}
		}
	}
	return users
}
