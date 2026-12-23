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
// The part of an ID after "albums:" is a list type of the Subsonic call getAlbumList2.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbumlist2/
var rootMenu = []smapi.MediaCollection{
	{ID: "artists", ItemType: smapi.ItemContainer, Title: "Artists"},
	{ID: albumListPrefix + "alphabeticalByName", ItemType: smapi.ItemAlbumList, Title: "Albums"},
	{ID: albumListPrefix + "random", ItemType: smapi.ItemAlbumList, Title: "Random"},
	{ID: albumListPrefix + "starred", ItemType: smapi.ItemAlbumList, Title: "Favourites"},
	{ID: albumListPrefix + "highest", ItemType: smapi.ItemAlbumList, Title: "Top Rated"},
	{ID: albumListPrefix + "newest", ItemType: smapi.ItemAlbumList, Title: "Recently Added"},
	{ID: albumListPrefix + "recent", ItemType: smapi.ItemAlbumList, Title: "Recently Played"},
	{ID: albumListPrefix + "frequent", ItemType: smapi.ItemAlbumList, Title: "Most Played"},
	{ID: "playlists", ItemType: smapi.ItemContainer, Title: "Playlists"},
	{ID: "genres", ItemType: smapi.ItemContainer, Title: "Genres"},
	{ID: "folders", ItemType: smapi.ItemContainer, Title: "Folders"},
}

// albumListTypes are the list types of getAlbumList2 that gonos reads page by page.
// An ID with any other type is not found. The list "albums:random" is read in one call.
var albumListTypes = map[string]bool{
	"alphabeticalByName": true,
	"starred":            true,
	"highest":            true,
	"newest":             true,
	"recent":             true,
	"frequent":           true,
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
		if value == "random" {
			return c.randomAlbumList(ctx, p)
		}
		if !albumListTypes[value] {
			return smapi.MediaList{}, smapi.ErrItemNotFound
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
