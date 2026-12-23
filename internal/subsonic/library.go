package subsonic

import (
	"context"
	"errors"
	"net/url"
	"strconv"
)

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

// AlbumList selects one album list of getAlbumList2.
type AlbumList struct {
	Type  string // such as "newest"
	Genre string // only for the list type "byGenre"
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
