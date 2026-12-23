package subsonic

import (
	"context"
	"errors"
	"net/url"
)

// Song is a song in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/child/
type Song struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	// ArtistID and AlbumID are empty when the server sends no ID.
	ArtistID string `json:"artistId"`
	AlbumID  string `json:"albumId"`
	Track    int    `json:"track"`
	// Duration is the length of the song in seconds.
	Duration    int    `json:"duration"`
	ContentType string `json:"contentType"`
	// TranscodedContentType is the type of the stream when Subsonic converts the song.
	// It is empty when Subsonic sends the file as it is.
	TranscodedContentType string `json:"transcodedContentType"`
	// Starred is the date when the user gave the song a star.
	// It is empty for a song without a star.
	Starred string `json:"starred"`
	// CoverArt is the ID of the cover image, which can differ from the cover of the album.
	// It is empty for a song without a cover.
	CoverArt string `json:"coverArt"`
}

// Song returns the song with the given ID.
//
// See: https://opensubsonic.github.io/docs/endpoints/getsong/
func (c *Client) Song(ctx context.Context, creds Credentials, songID string) (Song, error) {
	resp, err := c.get(ctx, creds, "getSong", url.Values{"id": {songID}})
	if err != nil {
		return Song{}, err
	}

	if resp.Song.ID == "" {
		return Song{}, errors.New("subsonic getSong: no song in the response")
	}
	return resp.Song, nil
}

// Star marks the song with the given ID as a favorite of the user.
//
// See: https://opensubsonic.github.io/docs/endpoints/star/
func (c *Client) Star(ctx context.Context, creds Credentials, songID string) error {
	_, err := c.get(ctx, creds, "star", url.Values{"id": {songID}})
	return err
}

// Unstar removes the mark that Star sets.
//
// See: https://opensubsonic.github.io/docs/endpoints/unstar/
func (c *Client) Unstar(ctx context.Context, creds Credentials, songID string) error {
	_, err := c.get(ctx, creds, "unstar", url.Values{"id": {songID}})
	return err
}
