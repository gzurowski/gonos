package catalog

import (
	"slices"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// maxPageSize is the largest page that Sonos S2 accepts.
//
// See: https://docs.sonos.com/docs/add-pagination
const maxPageSize = 100

type pageRequest struct {
	index int
	count int
}

// Sonos expects the requested index even past the end of the list.
func newPageRequest(index, count int) pageRequest {
	return pageRequest{index: max(index, 0), count: min(max(count, 0), maxPageSize)}
}

// Slice in two steps because index + count can overflow.
func window[T any](items []T, p pageRequest) []T {
	items = items[min(p.index, len(items)):]
	return items[:min(p.count, len(items))]
}

func (p pageRequest) menu(items []smapi.MediaCollection) smapi.MediaList {
	entries := slices.Clone(window(items, p))
	return smapi.MediaList{Index: p.index, Count: len(entries), Total: len(items), Collections: entries}
}

// Select the page before mapping so only its items need cover URLs.
func collectionPage[T any](items []T, p pageRequest, item func(T) smapi.MediaCollection) smapi.MediaList {
	collections := mapItems(window(items, p), item)
	return smapi.MediaList{Index: p.index, Count: len(collections), Total: len(items), Collections: collections}
}

func (c *Catalog) trackPage(songs []subsonic.Song, p pageRequest) smapi.MediaList {
	tracks := mapItems(window(songs, p), c.trackItem)
	return smapi.MediaList{Index: p.index, Count: len(tracks), Total: len(songs), Metadata: tracks}
}
