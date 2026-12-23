package catalog

import (
	"context"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
)

// maxSearchResults is the largest number of matches that gonos shows of one search.
// Subsonic reports no total for a search, so Gonos reads the matches up to this number and counts them.
const maxSearchResults = 100

// maxTermLength is the longest search term in bytes that Gonos sends to Subsonic.
const maxTermLength = 128

// searchMenu is the list of the search categories.
// The Sonos desktop apps read it with a getMetadata request for the ID "search".
// The phone apps get the same IDs from the Sonos developer portal.
// Sonos sends the ID of a category back as the ID of a search request.
//
// See: https://docs.sonos.com/docs/add-search
var searchMenu = []smapi.MediaCollection{
	{ID: "artists", ItemType: smapi.ItemSearch, Title: "Artists"},
	{ID: "albums", ItemType: smapi.ItemSearch, Title: "Albums"},
	{ID: "tracks", ItemType: smapi.ItemSearch, Title: "Tracks"},
}

// Search returns one page of the items that match the term in the category with the given ID.
//
// See: https://docs.sonos.com/docs/search
func (c *Catalog) Search(ctx context.Context, id, term string, index, count int) (smapi.SearchResponse, error) {
	l, err := c.searchList(ctx, id, strings.TrimSpace(term), newPageRequest(index, count))
	if err != nil {
		return smapi.SearchResponse{}, err
	}
	return smapi.SearchResponse{Result: l}, nil
}

// Each page reads the first maxSearchResults matches to get the same total.
func (c *Catalog) searchList(ctx context.Context, id, term string, p pageRequest) (smapi.MediaList, error) {
	// Subsonic can return the whole library for an empty query.
	if term == "" || len(term) > maxTermLength {
		return smapi.MediaList{Index: p.index}, nil
	}
	switch id {
	case "artists":
		artists, err := c.client.SearchArtists(ctx, c.creds, term, maxSearchResults)
		return collectionPage(artists, p, c.artistItem), err
	case "albums":
		albums, err := c.client.SearchAlbums(ctx, c.creds, term, maxSearchResults)
		return collectionPage(albums, p, c.albumItem), err
	case "tracks":
		songs, err := c.client.SearchSongs(ctx, c.creds, term, maxSearchResults)
		return c.trackPage(songs, p), err
	}
	return smapi.MediaList{}, smapi.ErrItemNotFound
}
