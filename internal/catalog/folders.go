package catalog

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// A single music folder gives the user no choice, so the list is its directories.
func (c *Catalog) musicFolderList(ctx context.Context, p pageRequest) (smapi.MediaList, error) {
	folders, err := c.client.MusicFolders(ctx, c.creds)
	if err != nil {
		return smapi.MediaList{}, err
	}
	if len(folders) == 1 {
		return c.musicFolderDirectoryList(ctx, folders[0].ID, p)
	}
	return collectionPage(folders, p, musicFolderItem), nil
}

func musicFolderItem(f subsonic.MusicFolder) smapi.MediaCollection {
	return smapi.MediaCollection{ID: musicFolderPrefix + strconv.Itoa(f.ID), ItemType: smapi.ItemContainer, Title: f.Name}
}

func (c *Catalog) musicFolderDirectoryList(ctx context.Context, musicFolderID int, p pageRequest) (smapi.MediaList, error) {
	dirs, err := c.client.MusicFolderDirectories(ctx, c.creds, musicFolderID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return collectionPage(dirs, p, c.directoryItem), nil
}

func (c *Catalog) directoryListPage(ctx context.Context, directoryID string, p pageRequest) (smapi.MediaList, error) {
	d, err := c.client.DirectoryContent(ctx, c.creds, directoryID)
	if err != nil {
		return smapi.MediaList{}, err
	}

	// Tracks come first so their positions match the recursive playback list.
	list := c.trackPage(d.Songs, p)
	list.Total += len(d.Directories)
	dirs := window(d.Directories, pageRequest{
		index: max(p.index-len(d.Songs), 0),
		count: p.count - list.Count,
	})
	if len(dirs) == 0 {
		return list, nil
	}
	list.Collections = mapItems(dirs, c.directoryItem)
	list.Count += len(dirs)

	// Each directory needs a separate call to check for tracks. All calls share one timeout.
	ctx, cancel := context.WithTimeout(ctx, subsonic.RequestTimeout)
	defer cancel()
	for i, dir := range dirs {
		child, err := c.client.DirectoryContent(ctx, c.creds, dir.ID)
		if err != nil {
			// After the time limit, every further call fails at once, so stop and send the rest as containers.
			slog.Warn("directory kind check failed", "err", err)
			break
		}
		if len(child.Songs) == 0 {
			continue
		}
		list.Collections[i] = c.directoryAlbumItem(list.Collections[i], child.Songs[0])
	}
	return list, nil
}

// The Sonos app ignores canPlay on a container, so a directory that can be played is an album.
func (c *Catalog) directoryItem(d subsonic.Directory) smapi.MediaCollection {
	item := smapi.MediaCollection{
		ID:          directoryPrefix + d.ID,
		ItemType:    smapi.ItemContainer,
		Title:       d.Name,
		AlbumArtURI: c.artURI(c.creds, d.CoverArt),
	}
	// Only the count 0 says that the directory opens tracks and no directories.
	if d.AlbumCount == nil || *d.AlbumCount != 0 {
		return item
	}
	item.ItemType, item.CanPlay = smapi.ItemAlbum, true
	return item
}

// directoryAlbumItem returns the item of a directory with tracks of its own: an album that the user can play.
// A directory has no artist, so the album gets the artist of its first track.
// Gonic sends no cover for the directory that getMusicDirectory reads, so without a cover,
// the album gets the cover of its first track.
func (c *Catalog) directoryAlbumItem(item smapi.MediaCollection, first subsonic.Song) smapi.MediaCollection {
	item.ItemType, item.CanPlay = smapi.ItemAlbum, true
	item.Artist, item.ArtistID = first.Artist, prefixedID(artistPrefix, first.ArtistID)
	if item.AlbumArtURI == "" {
		item.AlbumArtURI = c.artURI(c.creds, first.CoverArt)
	}
	return item
}
