package subsonic

import (
	"context"
	"errors"
	"net/url"
)

// Artist is an artist in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/artistid3/
type Artist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// CoverArt is the ID of the cover image (optional).
	// Gonic sends the artist ID for an image from Last.fm, and otherwise the ID of an album of the artist.
	CoverArt string `json:"coverArt"`
}

// Artists returns all artists as one list, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getartists/
func (c *Client) Artists(ctx context.Context, creds Credentials) ([]Artist, error) {
	resp, err := c.get(ctx, creds, "getArtists", nil)
	if err != nil {
		return nil, err
	}
	var all []Artist
	for _, index := range resp.Artists.Index {
		all = append(all, index.Artist...)
	}
	return all, nil
}

// Artist returns the artist with the given ID.
//
// See: https://opensubsonic.github.io/docs/endpoints/getartist/
func (c *Client) Artist(ctx context.Context, creds Credentials, artistID string) (Artist, error) {
	resp, err := c.get(ctx, creds, "getArtist", url.Values{"id": {artistID}})
	if err != nil {
		return Artist{}, err
	}

	if resp.Artist.ID == "" {
		return Artist{}, errors.New("subsonic getArtist: no artist in the response")
	}
	return resp.Artist.Artist, nil
}

// ArtistAlbums returns the albums of the artist with the given ID, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getartist/
func (c *Client) ArtistAlbums(ctx context.Context, creds Credentials, artistID string) ([]Album, error) {
	resp, err := c.get(ctx, creds, "getArtist", url.Values{"id": {artistID}})
	if err != nil {
		return nil, err
	}
	return resp.Artist.Album, nil
}
