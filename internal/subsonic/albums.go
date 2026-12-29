package subsonic

import (
	"context"
	"errors"
	"net/url"
	"strconv"
)

// Album is an album in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/albumid3/
type Album struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Artist and ArtistID are empty when the server knows no artist of the album.
	Artist   string `json:"artist"`
	ArtistID string `json:"artistId"`
	// CoverArt is the ID of the cover image.
	CoverArt string `json:"coverArt"`
	// Year is 0 when the server knows no year of the album.
	Year int `json:"year"`
}

// Album returns the album with the given ID.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbum/
func (c *Client) Album(ctx context.Context, creds Credentials, albumID string) (Album, error) {
	resp, err := c.get(ctx, creds, "getAlbum", url.Values{"id": {albumID}})
	if err != nil {
		return Album{}, err
	}

	if resp.Album.ID == "" {
		return Album{}, errors.New("subsonic getAlbum: no album in the response")
	}
	return resp.Album.Album, nil
}

// AlbumSongs returns the songs of the album with the given ID, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbum/
func (c *Client) AlbumSongs(ctx context.Context, creds Credentials, albumID string) ([]Song, error) {
	resp, err := c.get(ctx, creds, "getAlbum", url.Values{"id": {albumID}})
	if err != nil {
		return nil, err
	}
	return resp.Album.Song, nil
}

// AlbumList selects one album list of getAlbumList2.
type AlbumList struct {
	Type     string // such as "newest"
	Genre    string // only for the list type "byGenre"
	FromYear int    // only for the list type "byYear": the first year
	ToYear   int    // only for the list type "byYear": the last year
}

// Albums returns one page of the given album list:
// at most size albums, from offset on.
// A Subsonic server sends at most 500 albums per call.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbumlist2/
func (c *Client) Albums(ctx context.Context, creds Credentials, list AlbumList, offset, size int) ([]Album, error) {
	if size <= 0 {
		return nil, nil
	}
	params := url.Values{
		"type":   {list.Type},
		"size":   {strconv.Itoa(size)},
		"offset": {strconv.Itoa(offset)},
	}
	if list.Genre != "" {
		params.Set("genre", list.Genre)
	}
	// No zero check: Gonic keeps an album without a year tag under the year 0.
	if list.Type == "byYear" {
		params.Set("fromYear", strconv.Itoa(list.FromYear))
		params.Set("toYear", strconv.Itoa(list.ToYear))
	}
	resp, err := c.get(ctx, creds, "getAlbumList2", params)
	if err != nil {
		return nil, err
	}

	albums := resp.AlbumList2.Album
	return albums[:min(len(albums), size)], nil
}

// AlbumCount returns the number of albums in the given album list.
// The server reports no total, so the caller gives the range that holds it: lo to hi.
// AlbumCount asks for the album in the middle of the range, and each answer halves the range.
func (c *Client) AlbumCount(ctx context.Context, creds Credentials, list AlbumList, lo, hi int) (int, error) {
	for lo < hi {
		mid := lo + (hi-lo)/2
		albums, err := c.Albums(ctx, creds, list, mid, 1)
		if err != nil {
			return 0, err
		}
		// No album at the position mid: the list has at most mid albums.
		if len(albums) == 0 {
			hi = mid
			continue
		}
		lo = mid + 1
	}
	return lo, nil
}
