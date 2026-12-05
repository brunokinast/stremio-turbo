package play

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rivulet-kodi/rivulet-engine/internal/types"
)

// An episode's sources, asked from the add-ons directly (as core does when
// the episode is opened): the modes that choose a source without the
// episode's page open (the Next slot, the mid-episode switch, downloads)
// use these. The client keeps the engine's list of add-ons current (PUT
// /addons).

// AddonTimeout bounds one add-on's answer.
const AddonTimeout = 15 * time.Second

// Fetcher gets a URL's body.
type Fetcher func(ctx context.Context, url string) ([]byte, error)

// Addons is the add-on list and the stream fetch.
type Addons struct {
	mu     sync.Mutex
	list   []types.Addon
	fetch  Fetcher
	listed bool
}

// NewAddons returns an empty list fetching with fetch.
func NewAddons(fetch Fetcher) *Addons { return &Addons{fetch: fetch} }

// Set replaces the list.
func (a *Addons) Set(list []types.Addon) {
	a.mu.Lock()
	a.list, a.listed = append([]types.Addon(nil), list...), true
	a.mu.Unlock()
}

// Known reports whether a client has sent the list.
func (a *Addons) Known() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.listed
}

func servesStreams(m types.AddonManifest, typ, id string) bool {
	for _, r := range m.Resources {
		if r.Name != "stream" {
			continue
		}
		types, prefixes := r.Types, r.IDPrefixes
		if types == nil {
			types = m.Types
		}
		if prefixes == nil {
			prefixes = m.IDPrefixes
		}
		if !contains(types, typ) {
			continue
		}
		if prefixes == nil {
			return true
		}
		for _, p := range prefixes {
			if strings.HasPrefix(id, p) {
				return true
			}
		}
	}
	return false
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// addonStream is a stream as an add-on sends it: core renames two fields,
// and the ranking reads core's names (title -> description, where Torrentio
// puts the size and seeders; sources -> announce).
type addonStream struct {
	types.Stream
	Sources []string `json:"sources"`
}

// Streams asks every add-on serving streams for typ and id, in parallel.
func (a *Addons) Streams(ctx context.Context, typ, id string) []types.StreamGroup {
	a.mu.Lock()
	list := append([]types.Addon(nil), a.list...)
	a.mu.Unlock()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var out []types.StreamGroup
	for _, addon := range list {
		if !servesStreams(addon.Manifest, typ, id) {
			continue
		}
		wg.Add(1)
		go func(addon types.Addon) {
			defer wg.Done()
			base := strings.TrimSuffix(addon.TransportURL, "/manifest.json")
			u := base + "/stream/" + url.PathEscape(typ) + "/" + jsEncodeURIComponent(id) + ".json"
			cctx, cancel := context.WithTimeout(ctx, AddonTimeout)
			defer cancel()
			body, err := a.fetch(cctx, u)
			if err != nil {
				return
			}
			var resp struct {
				Streams []addonStream `json:"streams"`
			}
			if json.Unmarshal(body, &resp) != nil {
				return
			}
			g := types.StreamGroup{Addon: types.StreamAddon{Manifest: types.StreamAddonManifest{Name: addon.Manifest.Name}}}
			for _, s := range resp.Streams {
				st := s.Stream
				if st.Description == "" {
					st.Description = st.Title
				}
				if st.Announce == nil {
					st.Announce = s.Sources
				}
				g.Streams = append(g.Streams, st)
			}
			mu.Lock()
			out = append(out, g)
			mu.Unlock()
		}(addon)
	}
	wg.Wait()
	return out
}

// EpisodeTiers is an episode's sources as ranked tiers, with its copies on
// disk, leaving out the torrents in exclude (known slow, or the one being
// replaced).
func EpisodeTiers(groups []types.StreamGroup, records []types.Download, videoID string, exclude map[string]bool) []*RankedTier {
	tiers := WithDisk(RankTiers(GroupByQuality(groups, ""), nil), records, videoID)
	if len(exclude) == 0 {
		return tiers
	}
	out := make([]*RankedTier, 0, len(tiers))
	for _, t := range tiers {
		nt := *t
		nt.Sources = nil
		for _, s := range t.Sources {
			if !exclude[s.InfoHash] {
				nt.Sources = append(nt.Sources, s)
			}
		}
		out = append(out, &nt)
	}
	return out
}
