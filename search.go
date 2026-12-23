package main

import (
	"context"
	"encoding/xml"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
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
var searchMenu = []mediaCollection{
	{ID: "artists", ItemType: itemSearch, Title: "Artists"},
	{ID: "albums", ItemType: itemSearch, Title: "Albums"},
	{ID: "tracks", ItemType: itemSearch, Title: "Tracks"},
}

// searchResponse represents the response from the search API.
// It contains one page of the matches.
//
// See: https://docs.sonos.com/docs/search
type searchResponse struct {
	XMLName xml.Name  `xml:"http://www.sonos.com/Services/1.1 searchResponse"`
	Result  mediaList `xml:"searchResult"`
}

// search returns one page of the items that match the term in the category with the given ID.
//
// See: https://docs.sonos.com/docs/search
func (s *server) search(ctx context.Context, creds subsonic.Credentials, id, term string, index, count int) (searchResponse, error) {
	l, err := s.searchList(ctx, creds, id, strings.TrimSpace(term))
	if err != nil {
		return searchResponse{}, subsonicFault(err)
	}
	return searchResponse{Result: page(l, index, count)}, nil
}

// searchList returns the first matches for the term, at most maxSearchResults.
// Every page reads them again, so the total is the same for each page.
// The category IDs are the IDs in searchMenu.
// A term that is empty or too long has no matches and makes no call:
// a Subsonic server answers an empty query with its whole library.
func (s *server) searchList(ctx context.Context, creds subsonic.Credentials, id, term string) (mediaList, error) {
	if term == "" || len(term) > maxTermLength {
		return mediaList{}, nil
	}
	switch id {
	case "artists":
		artists, err := s.subsonic.SearchArtists(ctx, creds, term, maxSearchResults)
		return mediaList{Collections: s.artistItems(creds, artists)}, err
	case "albums":
		albums, err := s.subsonic.SearchAlbums(ctx, creds, term, maxSearchResults)
		return mediaList{Collections: s.albumItems(creds, albums)}, err
	case "tracks":
		songs, err := s.subsonic.SearchSongs(ctx, creds, term, maxSearchResults)
		return mediaList{Metadata: s.trackItems(creds, songs)}, err
	}
	return mediaList{}, smapi.ErrItemNotFound
}
