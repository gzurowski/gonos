package main

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// musicFolderList returns the music folders, in the order of the server.
// Each one opens with the ID "musicFolder:" + its number.
// A single music folder gives the user no choice, so the list is its directories.
func (s *server) musicFolderList(ctx context.Context, creds subsonic.Credentials) (smapi.MediaList, error) {
	folders, err := s.subsonic.MusicFolders(ctx, creds)
	if err != nil {
		return smapi.MediaList{}, err
	}
	if len(folders) == 1 {
		return s.musicFolderDirectoryList(ctx, creds, folders[0].ID)
	}
	items := make([]smapi.MediaCollection, len(folders))
	for i, f := range folders {
		items[i] = smapi.MediaCollection{ID: "musicFolder:" + strconv.Itoa(f.ID), ItemType: smapi.ItemContainer, Title: f.Name}
	}
	return smapi.MediaList{Collections: items}, nil
}

// parseMusicFolderID returns the number in the ID of a music folder: "musicFolder:" + a number.
// Other text after the prefix is not an ID, so it does not reach Subsonic.
func parseMusicFolderID(id string) (int, bool) {
	number, ok := strings.CutPrefix(id, "musicFolder:")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(number)
	return n, err == nil
}

// musicFolderDirectoryList returns the directories at the top level of the music folder with the given number.
// Subsonic has no pages for them, so every page reads the whole list.
func (s *server) musicFolderDirectoryList(ctx context.Context, creds subsonic.Credentials, musicFolderID int) (smapi.MediaList, error) {
	dirs, err := s.subsonic.MusicFolderDirectories(ctx, creds, musicFolderID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return smapi.MediaList{Collections: s.directoryItems(creds, dirs)}, nil
}

// directoryList returns the tracks and the directories in the directory with the given Subsonic ID.
// Subsonic has no pages for a directory, so every page reads the whole directory.
func (s *server) directoryList(ctx context.Context, creds subsonic.Credentials, directoryID string) (smapi.MediaList, error) {
	d, err := s.subsonic.DirectoryContent(ctx, creds, directoryID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return smapi.MediaList{Metadata: s.trackItems(creds, d.Songs), Collections: s.directoryItems(creds, d.Directories)}, nil
}

// directoryTrackList returns the tracks in the directory with the given Subsonic ID, without its directories.
func (s *server) directoryTrackList(ctx context.Context, creds subsonic.Credentials, directoryID string) (smapi.MediaList, error) {
	d, err := s.subsonic.DirectoryContent(ctx, creds, directoryID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return smapi.MediaList{Metadata: s.trackItems(creds, d.Songs)}, nil
}

// directoryListPage returns the page of the directory with the given Subsonic ID that a request asks for.
// A directory in the page that has tracks of its own goes out as an album.
// Subsonic does not say in a list which directory has tracks, so gonos reads each directory
// of the page: one more call for each, one after the other, and at most maxPageSize.
func (s *server) directoryListPage(ctx context.Context, creds subsonic.Credentials, directoryID string, index, count int) (smapi.MediaList, error) {
	l, err := s.directoryList(ctx, creds, directoryID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	l = page(l, index, count)
	// All calls share one time limit, so a slow server cannot hold the request for one timeout per directory.
	ctx, cancel := context.WithTimeout(ctx, subsonic.RequestTimeout)
	defer cancel()
	for i, item := range l.Collections {
		// Every container in the list of a directory is a directory.
		d, err := s.subsonic.DirectoryContent(ctx, creds, strings.TrimPrefix(item.ID, "directory:"))
		if err != nil {
			// After the time limit, every further call fails at once, so stop and send the rest as containers.
			slog.Warn("directory kind check failed", "err", err)
			break
		}
		if len(d.Songs) == 0 {
			continue
		}
		l.Collections[i] = s.directoryAlbumItem(creds, item, d.Songs[0])
	}
	return l, nil
}

// directoryItems returns one item for each directory.
func (s *server) directoryItems(creds subsonic.Credentials, dirs []subsonic.Directory) []smapi.MediaCollection {
	items := make([]smapi.MediaCollection, len(dirs))
	for i, d := range dirs {
		items[i] = s.directoryItem(creds, d)
	}
	return items
}

// directoryItem returns the item for a directory.
// It opens with the ID "directory:" + the Subsonic ID of the directory.
// The Sonos app ignores canPlay on a container, so a directory that can be played is an album.
func (s *server) directoryItem(creds subsonic.Credentials, d subsonic.Directory) smapi.MediaCollection {
	item := smapi.MediaCollection{
		ID:          "directory:" + d.ID,
		ItemType:    smapi.ItemContainer,
		Title:       d.Name,
		AlbumArtURI: s.artURI(creds, d.CoverArt),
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
func (s *server) directoryAlbumItem(creds subsonic.Credentials, item smapi.MediaCollection, first subsonic.Song) smapi.MediaCollection {
	item.ItemType, item.CanPlay = smapi.ItemAlbum, true
	item.Artist, item.ArtistID = first.Artist, prefixedID("artist:", first.ArtistID)
	if item.AlbumArtURI == "" {
		item.AlbumArtURI = s.artURI(creds, first.CoverArt)
	}
	return item
}
