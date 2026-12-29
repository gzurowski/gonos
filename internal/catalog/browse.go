package catalog

import (
	"context"
	"slices"
	"strconv"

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
	{ID: "years", ItemType: smapi.ItemContainer, Title: "Years"},
	{ID: "folders", ItemType: smapi.ItemContainer, Title: "Folders"},
}

// The ID carries the list type for Subsonic's getAlbumList2 call.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbumlist2/
func albumListItem(listType, title string) smapi.MediaCollection {
	return smapi.MediaCollection{ID: albumListPrefix + listType, ItemType: smapi.ItemAlbumList, Title: title}
}

// rootMenuEntry returns a copy of the root menu entry with the given ID.
func rootMenuEntry(id string) (smapi.MediaCollection, bool) {
	i := slices.IndexFunc(rootMenu, func(entry smapi.MediaCollection) bool { return entry.ID == id })
	if i < 0 {
		return smapi.MediaCollection{}, false
	}
	return rootMenu[i], true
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
	case "years":
		return c.yearList(ctx, p)
	case "folders":
		return c.musicFolderList(ctx, p)
	}

	prefix, value := splitItemID(id)
	switch prefix {
	case albumListPrefix:
		if _, ok := rootMenuEntry(id); !ok {
			return smapi.MediaList{}, smapi.ErrItemNotFound
		}
		if value == randomAlbumListType {
			return c.randomAlbumList(ctx, p)
		}
		return c.albumListPage(ctx, subsonic.AlbumList{Type: value}, p)
	case genrePrefix:
		return c.genreAlbumList(ctx, value, p)
	case yearPrefix:
		return c.yearAlbumList(ctx, value, p)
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
