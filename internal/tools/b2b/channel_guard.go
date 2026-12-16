package b2b

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
)

// Channel guard
//
// On a Multi-Storefront (MSF) store, B2B Edition applies its own default
// channel access when a company/user is created without channelIds, which
// repeatedly landed demo accounts on the wrong storefront. A company has no
// storefront field of its own: its "Storefront" column is derived from its
// users' channelList, and PUT /companies/{id} cannot change it. So the only
// reliable fix is to be explicit at creation time, and to repair existing
// users via PUT /users/{id} (channelIds).
//
// validateChannelSelection therefore:
//   - requires channel_ids when the store has more than one B2B channel;
//   - rejects IDs that are not a B2B channelId, and calls out the common
//     mix-up of passing B2B's internal channel "id" instead of "channelId".
//
// It fails open (returns nil) if the channel list cannot be read, so an
// outage of GET /channels never blocks account creation.

// validateChannelSelection checks the channel arguments for a create/update.
// what names the operation for error messages (e.g. "company create").
func (ct *CompanyTools) validateChannelSelection(ctx context.Context, what string, channelIDs []int, originChannelID int) error {
	channels, err := ct.bc.ListB2BChannels(ctx)
	if err != nil || len(channels) == 0 {
		return nil
	}

	if len(channelIDs) == 0 && len(channels) > 1 {
		return fmt.Errorf("%s: channel_ids is required on a multi-storefront store (%d B2B channels). "+
			"If omitted, B2B Edition applies its own default and the account can end up on the wrong storefront, "+
			"which cannot be undone at company level. Pass the intended storefront channelId(s) — one of: %s. "+
			"Use catalog/channels/list to match IDs to storefront names",
			what, len(channels), describeChannels(channels))
	}

	known := make(map[int]bool, len(channels))
	internal := make(map[int]int, len(channels)) // B2B internal id -> channelId
	for _, ch := range channels {
		known[ch.ChannelID] = true
		internal[ch.ID] = ch.ChannelID
	}
	check := func(label string, id int) error {
		if known[id] {
			return nil
		}
		if cid, ok := internal[id]; ok {
			return fmt.Errorf("%s: %s %d is B2B Edition's internal channel id, not a channelId — use %d instead", what, label, id, cid)
		}
		return fmt.Errorf("%s: %s %d is not a B2B Edition storefront channel. Valid channelIds: %s", what, label, id, describeChannels(channels))
	}
	for i, id := range channelIDs {
		if err := check(fmt.Sprintf("channel_ids[%d]", i), id); err != nil {
			return err
		}
	}
	if originChannelID > 0 {
		if err := check("origin_channel_id", originChannelID); err != nil {
			return err
		}
	}
	return nil
}

func describeChannels(channels []bigcommerce.B2BChannel) string {
	parts := make([]string, 0, len(channels))
	for _, ch := range channels {
		label := fmt.Sprintf("%d", ch.ChannelID)
		var meta []string
		if ch.Name != "" {
			meta = append(meta, ch.Name)
		}
		if ch.Platform != "" {
			meta = append(meta, ch.Platform)
		}
		if ch.Status != "" {
			meta = append(meta, ch.Status)
		}
		if len(meta) > 0 {
			label += " (" + strings.Join(meta, ", ") + ")"
		}
		parts = append(parts, label)
	}
	return strings.Join(parts, "; ")
}

// userChannelIDs returns the sorted channelIds of a user's B2B channelList.
func userChannelIDs(u bigcommerce.B2BUser) []int {
	ids := make([]int, 0, len(u.ChannelList))
	for _, ch := range u.ChannelList {
		ids = append(ids, ch.ChannelID)
	}
	sort.Ints(ids)
	return ids
}

func sameIntSet(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	x := append([]int(nil), a...)
	y := append([]int(nil), b...)
	sort.Ints(x)
	sort.Ints(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// channelMismatches lists users whose B2B channelList does not equal want.
// Users whose response carries no channelList are skipped (nothing to compare).
func channelMismatches(users []bigcommerce.B2BUser, want []int) []map[string]any {
	var out []map[string]any
	for _, u := range users {
		if len(u.ChannelList) == 0 {
			continue
		}
		if got := userChannelIDs(u); !sameIntSet(got, want) {
			out = append(out, map[string]any{"user_id": u.ID, "email": u.Email, "channel_ids": got})
		}
	}
	return out
}

// storefrontsFromUsers summarises a company's storefronts as the union of its
// users' B2B channelList, with a per-channel user count. The B2B Edition
// Companies page "Storefront" column reflects the same data.
func storefrontsFromUsers(users []bigcommerce.B2BUser) []map[string]any {
	type agg struct {
		name  string
		users int
	}
	byID := map[int]*agg{}
	for _, u := range users {
		for _, ch := range u.ChannelList {
			a := byID[ch.ChannelID]
			if a == nil {
				a = &agg{name: ch.ChannelName}
				byID[ch.ChannelID] = a
			}
			a.users++
		}
	}
	ids := make([]int, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		out = append(out, map[string]any{"channel_id": id, "name": byID[id].name, "user_count": byID[id].users})
	}
	return out
}
