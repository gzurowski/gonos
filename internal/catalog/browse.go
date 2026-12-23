package catalog

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// maxIDLength is the longest ID that a getMetadata request can hold, by the Sonos docs.
// An item with a longer ID could not be opened, so genreList and playlistList leave it out.
// gonos counts bytes, which is the strict reading of the limit.
//
// See: https://docs.sonos.com/docs/getmetadata
const maxIDLength = 128

// rootMenu is the list that Sonos shows when the user opens gonos.
// The part of an ID after "albums:" is a list type of the Subsonic call getAlbumList2.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbumlist2/
var rootMenu = []smapi.MediaCollection{
	{ID: "artists", ItemType: smapi.ItemContainer, Title: "Artists"},
	{ID: "albums:alphabeticalByName", ItemType: smapi.ItemAlbumList, Title: "Albums"},
	{ID: "albums:random", ItemType: smapi.ItemAlbumList, Title: "Random"},
	{ID: "albums:starred", ItemType: smapi.ItemAlbumList, Title: "Favourites"},
	{ID: "albums:highest", ItemType: smapi.ItemAlbumList, Title: "Top Rated"},
	{ID: "albums:newest", ItemType: smapi.ItemAlbumList, Title: "Recently Added"},
	{ID: "albums:recent", ItemType: smapi.ItemAlbumList, Title: "Recently Played"},
	{ID: "albums:frequent", ItemType: smapi.ItemAlbumList, Title: "Most Played"},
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
	case "albums:random":
		return c.randomAlbumList(ctx, p)
	case "playlists":
		return c.playlistList(ctx, p)
	case "genres":
		return c.genreList(ctx, p)
	case "folders":
		return c.musicFolderList(ctx, p)
	}
	if listType, ok := strings.CutPrefix(id, "albums:"); ok && albumListTypes[listType] {
		return c.albumListPage(ctx, subsonic.AlbumList{Type: listType}, p)
	}
	if name, ok := strings.CutPrefix(id, "genre:"); ok && name != "" {
		return c.albumListPage(ctx, subsonic.AlbumList{Type: "byGenre", Genre: name}, p)
	}
	if directoryID, ok := strings.CutPrefix(id, "directory:"); ok && directoryID != "" {
		return c.directoryListPage(ctx, directoryID, p)
	}
	if artistID, ok := strings.CutPrefix(id, "artist:"); ok && artistID != "" {
		return c.artistAlbumList(ctx, artistID, p)
	}
	if albumID, ok := strings.CutPrefix(id, "album:"); ok && albumID != "" {
		return c.albumTrackList(ctx, albumID, p)
	}
	if playlistID, ok := strings.CutPrefix(id, "playlist:"); ok && playlistID != "" {
		return c.playlistTrackList(ctx, playlistID, p)
	}
	if musicFolderID, ok := parseMusicFolderID(id); ok {
		return c.musicFolderDirectoryList(ctx, musicFolderID, p)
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
		return g.Name == "" || g.AlbumCount <= 0 || len(g.Name) > maxIDLength-len("genre:")
	})
	slices.SortStableFunc(genres, func(a, b subsonic.Genre) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return collectionPage(genres, p, genreItem), nil
}

func genreItem(g subsonic.Genre) smapi.MediaCollection {
	return smapi.MediaCollection{ID: "genre:" + g.Name, ItemType: smapi.ItemAlbumList, Title: g.Name}
}

func (c *Catalog) playlistList(ctx context.Context, p pageRequest) (smapi.MediaList, error) {
	playlists, err := c.client.Playlists(ctx, c.creds)
	if err != nil {
		return smapi.MediaList{}, err
	}
	// Gonic builds the ID from the file name of the playlist, so it can have any length.
	playlists = slices.DeleteFunc(playlists, func(playlist subsonic.Playlist) bool {
		return len(playlist.ID) > maxIDLength-len("playlist:")
	})
	return collectionPage(playlists, p, c.playlistItem), nil
}

func (c *Catalog) playlistItem(playlist subsonic.Playlist) smapi.MediaCollection {
	return smapi.MediaCollection{
		ID:          "playlist:" + playlist.ID,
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
