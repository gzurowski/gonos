package subsonic

import (
	"context"
	"net/url"
	"strconv"
)

// searchResult3 holds the artists, albums and songs that match a query.
//
// See: https://opensubsonic.github.io/docs/responses/searchresult3/
type searchResult3 struct {
	Artist []Artist `json:"artist"`
	Album  []Album  `json:"album"`
	Song   []Song   `json:"song"`
}

// SearchArtists returns the first artists that match the query, at most count of them.
func (c *Client) SearchArtists(ctx context.Context, creds Credentials, query string, count int) ([]Artist, error) {
	result, err := c.search(ctx, creds, query, "artist", count)
	return result.Artist, err
}

// SearchAlbums returns the first albums that match the query, at most count of them.
func (c *Client) SearchAlbums(ctx context.Context, creds Credentials, query string, count int) ([]Album, error) {
	result, err := c.search(ctx, creds, query, "album", count)
	return result.Album, err
}

// SearchSongs returns the first songs that match the query, at most count of them.
func (c *Client) SearchSongs(ctx context.Context, creds Credentials, query string, count int) ([]Song, error) {
	result, err := c.search(ctx, creds, query, "song", count)
	return result.Song, err
}

// search returns the first items of one kind that match the query, at most count of them.
// kind is "artist", "album" or "song".
// The counts of the other two kinds are 0, so the server sends one kind only.
//
// See: https://opensubsonic.github.io/docs/endpoints/search3/
func (c *Client) search(ctx context.Context, creds Credentials, query, kind string, count int) (searchResult3, error) {
	if count <= 0 {
		return searchResult3{}, nil
	}
	params := url.Values{
		"query":       {query},
		"artistCount": {"0"},
		"albumCount":  {"0"},
		"songCount":   {"0"},
	}
	params.Set(kind+"Count", strconv.Itoa(count))
	resp, err := c.get(ctx, creds, "search3", params)
	if err != nil {
		return searchResult3{}, err
	}

	// No list has more items than count, also when the server sends more.
	result := resp.SearchResult3
	result.Artist = result.Artist[:min(len(result.Artist), count)]
	result.Album = result.Album[:min(len(result.Album), count)]
	result.Song = result.Song[:min(len(result.Song), count)]
	return result, nil
}
