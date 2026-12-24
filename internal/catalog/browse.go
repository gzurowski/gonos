package catalog

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// rootMenu is the list that Sonos shows when the user opens gonos.
var rootMenu = []smapi.MediaCollection{
	{ID: "artists", ItemType: smapi.ItemContainer, Title: "Artists"},
	albumListItem("alphabeticalByName", "Albums"),
	albumListItem(randomAlbumListType, "Random"),
	albumListItem("starred", "Favourites"),
	albumListItem("highest", "Top Rated"),
	albumListItem("newest", "Recently Added"),
	albumListItem("recent", "Recently Played"),
	albumListItem("frequent", "Most Played"),
	{ID: "playlists", ItemType: smapi.ItemContainer, Title: "Playlists"},
	{ID: "genres", ItemType: smapi.ItemContainer, Title: "Genres"},
	{ID: "folders", ItemType: smapi.ItemContainer, Title: "Folders"},
}

// The ID carries the list type for Subsonic's getAlbumList2 call.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbumlist2/
func albumListItem(listType, title string) smapi.MediaCollection {
	return smapi.MediaCollection{ID: albumListPrefix + listType, ItemType: smapi.ItemAlbumList, Title: title}
}

func isRootAlbumList(id string) bool {
	return slices.ContainsFunc(rootMenu, func(item smapi.MediaCollection) bool {
		return item.ID == id && item.ItemType == smapi.ItemAlbumList
	})
}

// Subsonic pages most album lists. The catalog pages the other lists locally.
func (c *Catalog) listPage(ctx context.Context, id string, p pageRequest) (smapi.MediaList, error) {
	switch id {
	case "root":
		return p.menu(rootMenu), nil
	case "search":
		return p.menu(searchMenu), nil
	case "artists":
		return c.artistList(ctx, p)
	case "playlists":
		return c.playlistList(ctx, p)
	case "genres":
		return c.genreList(ctx, p)
	case "folders":
		return c.musicFolderList(ctx, p)
	}

	prefix, value := splitItemID(id)
	switch prefix {
	case albumListPrefix:
		if !isRootAlbumList(id) {
			return smapi.MediaList{}, smapi.ErrItemNotFound
		}
		if value == randomAlbumListType {
			return c.randomAlbumList(ctx, p)
		}
		return c.albumListPage(ctx, subsonic.AlbumList{Type: value}, p)
	case genrePrefix:
		return c.albumListPage(ctx, subsonic.AlbumList{Type: "byGenre", Genre: value}, p)
	case directoryPrefix:
		return c.directoryListPage(ctx, value, p)
	case artistPrefix:
		return c.artistAlbumList(ctx, value, p)
	case albumPrefix:
		return c.albumTrackList(ctx, value, p)
	case playlistPrefix:
		return c.playlistTrackList(ctx, value, p)
	case musicFolderPrefix:
		folderID, err := strconv.Atoi(value)
		if err != nil {
			return smapi.MediaList{}, smapi.ErrItemNotFound
		}
		return c.musicFolderDirectoryList(ctx, folderID, p)
	}
	return smapi.MediaList{}, smapi.ErrItemNotFound
}

func (c *Catalog) artistList(ctx context.Context, p pageRequest) (smapi.MediaList, error) {
	artists, err := c.client.Artists(ctx, c.creds)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return collectionPage(artists, p, c.artistItem), nil
}

func (c *Catalog) genreList(ctx context.Context, p pageRequest) (smapi.MediaList, error) {
	genres, err := c.client.Genres(ctx, c.creds)
	if err != nil {
		return smapi.MediaList{}, err
	}
	genres = slices.DeleteFunc(genres, func(g subsonic.Genre) bool {
		return g.Name == "" || g.AlbumCount <= 0 || len(g.Name) > maxIDLength-len(genrePrefix)
	})
	slices.SortStableFunc(genres, func(a, b subsonic.Genre) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return collectionPage(genres, p, genreItem), nil
}

func genreItem(g subsonic.Genre) smapi.MediaCollection {
	return smapi.MediaCollection{ID: genrePrefix + g.Name, ItemType: smapi.ItemAlbumList, Title: g.Name}
}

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
