package catalog

import "github.com/gzurowski/gonos/internal/smapi"

// maxPageSize is the largest page that Sonos S2 accepts.
//
// See: https://docs.sonos.com/docs/add-pagination
const maxPageSize = 100

// page returns the part of the list l that a request asks for: at most count items
// from index on, and never more than maxPageSize. Tracks count before containers,
// which is the order they are sent in.
// Sonos rejects a page with more items than it asked for.
//
// See: https://docs.sonos.com/docs/add-pagination
func page(l smapi.MediaList, index, count int) smapi.MediaList {
	tracks, containers := len(l.Metadata), len(l.Collections)
	// Both numbers come from the request. They are clamped and never added,
	// so they cannot overflow or reach outside the list.
	index, count = max(index, 0), min(max(count, 0), maxPageSize)
	l.Metadata = window(l.Metadata, index, count)
	l.Collections = window(l.Collections, max(index-tracks, 0), count-len(l.Metadata))
	l.Index, l.Count, l.Total = index, len(l.Metadata)+len(l.Collections), tracks+containers
	return l
}

// window returns at most count of the items, from index on.
func window[T any](items []T, index, count int) []T {
	items = items[min(index, len(items)):]
	return items[:min(count, len(items))]
}
