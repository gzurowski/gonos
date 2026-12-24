package catalog

import (
	"context"
	"slices"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

func (c *Catalog) playlistList(ctx context.Context, p pageRequest) (smapi.MediaList, error) {
	playlists, err := c.client.Playlists(ctx, c.creds)
	if err != nil {
		return smapi.MediaList{}, err
	}
	// Gonic builds the ID from the file name of the playlist, so it can have any length.
	playlists = slices.DeleteFunc(playlists, func(playlist subsonic.Playlist) bool {
		return len(playlist.ID) > maxIDLength-len(playlistPrefix)
	})
	return collectionPage(playlists, p, c.playlistItem), nil
}

func (c *Catalog) playlistItem(playlist subsonic.Playlist) smapi.MediaCollection {
	return smapi.MediaCollection{
		ID:          playlistPrefix + playlist.ID,
		ItemType:    smapi.ItemPlaylist,
		Title:       playlist.Name,
		CanPlay:     true,
		AlbumArtURI: c.artURI(c.creds, playlist.CoverArt),
	}
}

func (c *Catalog) playlistTrackList(ctx context.Context, playlistID string, p pageRequest) (smapi.MediaList, error) {
	songs, err := c.client.PlaylistSongs(ctx, c.creds, playlistID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return c.trackPage(songs, p), nil
}
