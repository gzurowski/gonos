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

// listPage returns the page of the list with the given ID that a request asks for.
// An album list can be very long, so Subsonic cuts its page.
// gonos reads every other list as a whole and cuts the page itself.
// A directory needs more calls, but only for the items in its page.
func (c *Catalog) listPage(ctx context.Context, id string, index, count int) (smapi.MediaList, error) {
	if listType, ok := strings.CutPrefix(id, "albums:"); ok && albumListTypes[listType] {
		return c.albumListPage(ctx, subsonic.AlbumList{Type: listType}, index, count)
	}
	if name, ok := strings.CutPrefix(id, "genre:"); ok && name != "" {
		return c.albumListPage(ctx, subsonic.AlbumList{Type: "byGenre", Genre: name}, index, count)
	}
	if directoryID, ok := strings.CutPrefix(id, "directory:"); ok && directoryID != "" {
		return c.directoryListPage(ctx, directoryID, index, count)
	}
	l, err := c.list(ctx, id)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return page(l, index, count), nil
}

// list returns the whole list with the given ID.
// Only its items are set: page adds the numbers.
func (c *Catalog) list(ctx context.Context, id string) (smapi.MediaList, error) {
	switch id {
	case "root":
		return smapi.MediaList{Collections: rootMenu}, nil
	case "search":
		return smapi.MediaList{Collections: searchMenu}, nil
	case "artists":
		return c.artistList(ctx)
	case "albums:random":
		return c.randomAlbumList(ctx)
	case "playlists":
		return c.playlistList(ctx)
	case "genres":
		return c.genreList(ctx)
	case "folders":
		return c.musicFolderList(ctx)
	}
	if artistID, ok := strings.CutPrefix(id, "artist:"); ok && artistID != "" {
		return c.artistAlbumList(ctx, artistID)
	}
	if albumID, ok := strings.CutPrefix(id, "album:"); ok && albumID != "" {
		return c.albumTrackList(ctx, albumID)
	}
	if playlistID, ok := strings.CutPrefix(id, "playlist:"); ok && playlistID != "" {
		return c.playlistTrackList(ctx, playlistID)
	}
	if musicFolderID, ok := parseMusicFolderID(id); ok {
		return c.musicFolderDirectoryList(ctx, musicFolderID)
	}
	return smapi.MediaList{}, smapi.ErrItemNotFound
}

// artistList returns the artists of the user.
// Subsonic has no pages for artists, so every page reads the whole list.
func (c *Catalog) artistList(ctx context.Context) (smapi.MediaList, error) {
	artists, err := c.client.Artists(ctx, c.creds)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return smapi.MediaList{Collections: c.artistItems(artists)}, nil
}

// genreList returns the genres that have albums, sorted by name.
// Each one opens with the ID "genre:" + its name.
func (c *Catalog) genreList(ctx context.Context) (smapi.MediaList, error) {
	genres, err := c.client.Genres(ctx, c.creds)
	if err != nil {
		return smapi.MediaList{}, err
	}
	slices.SortStableFunc(genres, func(a, b subsonic.Genre) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	var items []smapi.MediaCollection
	for _, g := range genres {
		id := "genre:" + g.Name
		// The name comes from the tags of the music files, so it can have any length.
		if g.Name == "" || g.AlbumCount <= 0 || len(id) > maxIDLength {
			continue
		}
		items = append(items, smapi.MediaCollection{ID: id, ItemType: smapi.ItemAlbumList, Title: g.Name})
	}
	return smapi.MediaList{Collections: items}, nil
}

// playlistList returns the playlists that the user can play, in the order of the server.
// Each one opens with the ID "playlist:" + its Subsonic ID.
func (c *Catalog) playlistList(ctx context.Context) (smapi.MediaList, error) {
	playlists, err := c.client.Playlists(ctx, c.creds)
	if err != nil {
		return smapi.MediaList{}, err
	}
	var items []smapi.MediaCollection
	for _, p := range playlists {
		id := "playlist:" + p.ID
		// Gonic builds the ID from the file name of the playlist, so it can have any length.
		if len(id) > maxIDLength {
			continue
		}
		items = append(items, smapi.MediaCollection{
			ID:          id,
			ItemType:    smapi.ItemPlaylist,
			Title:       p.Name,
			CanPlay:     true,
			AlbumArtURI: c.artURI(c.creds, p.CoverArt),
		})
	}
	return smapi.MediaList{Collections: items}, nil
}

// playlistTrackList returns the tracks of the playlist with the given Subsonic ID.
// Subsonic has no pages for a playlist, so every page reads the whole playlist.
func (c *Catalog) playlistTrackList(ctx context.Context, playlistID string) (smapi.MediaList, error) {
	songs, err := c.client.PlaylistSongs(ctx, c.creds, playlistID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return smapi.MediaList{Metadata: c.trackItems(songs)}, nil
}
