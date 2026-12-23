package subsonic

import (
	"context"
	"net/url"
)

// Playlist is a playlist in the music library.
//
// See: https://opensubsonic.github.io/docs/responses/playlist/
type Playlist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// CoverArt is the ID of the cover image (optional).
	// Note:  Gonic sends none.
	CoverArt string `json:"coverArt"`
}

// Playlists returns the playlists that the user can play, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getplaylists/
func (c *Client) Playlists(ctx context.Context, creds Credentials) ([]Playlist, error) {
	resp, err := c.get(ctx, creds, "getPlaylists", nil)
	if err != nil {
		return nil, err
	}
	return resp.Playlists.Playlist, nil
}

// PlaylistSongs returns the songs of the playlist with the given ID, in the order of the playlist.
//
// See: https://opensubsonic.github.io/docs/endpoints/getplaylist/
func (c *Client) PlaylistSongs(ctx context.Context, creds Credentials, playlistID string) ([]Song, error) {
	resp, err := c.get(ctx, creds, "getPlaylist", url.Values{"id": {playlistID}})
	if err != nil {
		return nil, err
	}
	return resp.Playlist.Entry, nil
}
