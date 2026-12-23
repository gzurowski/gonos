package subsonic

import "context"

// Genre is a genre in the music library. It has no ID: its name identifies it.
//
// See: https://opensubsonic.github.io/docs/responses/genre/
type Genre struct {
	Name       string `json:"value"`
	AlbumCount int    `json:"albumCount"`
}

// Genres returns all genres, in the order of the server.
//
// See: https://opensubsonic.github.io/docs/endpoints/getgenres/
func (c *Client) Genres(ctx context.Context, creds Credentials) ([]Genre, error) {
	resp, err := c.get(ctx, creds, "getGenres", nil)
	if err != nil {
		return nil, err
	}
	return resp.Genres.Genre, nil
}
