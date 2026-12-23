package main

import (
	"context"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// getMetadata returns one page of the list with the given ID,
// read from Subsonic as the user in creds.
//
// See: https://docs.sonos.com/docs/getmetadata
func (s *server) getMetadata(ctx context.Context, creds subsonic.Credentials, id string, index, count int) (smapi.GetMetadataResponse, error) {
	l, err := s.listPage(ctx, creds, id, index, count)
	if err != nil {
		return smapi.GetMetadataResponse{}, subsonicFault(err)
	}
	return smapi.GetMetadataResponse{Result: l}, nil
}

// getMetadataRecursive returns one page of the tracks below the item with the given ID.
// Sonos sets the flag "recursive" to get the tracks of an item that it plays as a whole.
// A directory also lists directories, which are left out. Every other list goes out as it is.
//
// See: https://docs.sonos.com/docs/getmetadata
func (s *server) getMetadataRecursive(ctx context.Context, creds subsonic.Credentials, id string, index, count int) (smapi.GetMetadataResponse, error) {
	directoryID, ok := strings.CutPrefix(id, "directory:")
	if !ok || directoryID == "" {
		return s.getMetadata(ctx, creds, id, index, count)
	}
	l, err := s.directoryTrackList(ctx, creds, directoryID)
	if err != nil {
		return smapi.GetMetadataResponse{}, subsonicFault(err)
	}
	return smapi.GetMetadataResponse{Result: page(l, index, count)}, nil
}

// getMediaMetadata returns the track with the given ID.
// The player asks for it when it plays the track.
//
// See: https://docs.sonos.com/docs/getmediametadata
func (s *server) getMediaMetadata(ctx context.Context, creds subsonic.Credentials, id string) (smapi.GetMediaMetadataResponse, error) {
	item, err := s.track(ctx, creds, id)
	if err != nil {
		return smapi.GetMediaMetadataResponse{}, err
	}
	return smapi.GetMediaMetadataResponse{Result: item}, nil
}

// getExtendedMetadata returns the artist, the album, the directory or the track with the given ID.
// The Sonos app asks for it to show more information about an item.
//
// See: https://docs.sonos.com/docs/getextendedmetadata
func (s *server) getExtendedMetadata(ctx context.Context, creds subsonic.Credentials, id string) (smapi.GetExtendedMetadataResponse, error) {
	item, err := s.extendedItem(ctx, creds, id)
	if err != nil {
		return smapi.GetExtendedMetadataResponse{}, err
	}
	return smapi.GetExtendedMetadataResponse{Result: item}, nil
}

// extendedItem returns the item with the given ID.
// An ID that is not the ID of an artist, an album or a directory must be the ID of a track.
func (s *server) extendedItem(ctx context.Context, creds subsonic.Credentials, id string) (smapi.ExtendedMetadata, error) {
	if artistID, ok := strings.CutPrefix(id, "artist:"); ok && artistID != "" {
		return s.extendedArtist(ctx, creds, artistID)
	}
	if albumID, ok := strings.CutPrefix(id, "album:"); ok && albumID != "" {
		return s.extendedAlbum(ctx, creds, albumID)
	}
	if directoryID, ok := strings.CutPrefix(id, "directory:"); ok && directoryID != "" {
		return s.extendedDirectory(ctx, creds, directoryID)
	}
	item, err := s.track(ctx, creds, id)
	if err != nil {
		return smapi.ExtendedMetadata{}, err
	}
	return smapi.ExtendedMetadata{Metadata: &item}, nil
}

// extendedArtist returns the item of the artist with the given Subsonic ID.
func (s *server) extendedArtist(ctx context.Context, creds subsonic.Credentials, artistID string) (smapi.ExtendedMetadata, error) {
	a, err := s.subsonic.Artist(ctx, creds, artistID)
	if err != nil {
		return smapi.ExtendedMetadata{}, subsonicFault(err)
	}
	return smapi.ExtendedMetadata{Collection: new(s.artistItem(creds, a))}, nil
}

// extendedAlbum returns the item of the album with the given Subsonic ID.
func (s *server) extendedAlbum(ctx context.Context, creds subsonic.Credentials, albumID string) (smapi.ExtendedMetadata, error) {
	a, err := s.subsonic.Album(ctx, creds, albumID)
	if err != nil {
		return smapi.ExtendedMetadata{}, subsonicFault(err)
	}
	return smapi.ExtendedMetadata{Collection: new(s.albumItem(creds, a))}, nil
}

// extendedDirectory returns the item of the directory with the given Subsonic ID.
// As in a list below the first level, a directory with tracks of its own is an album.
func (s *server) extendedDirectory(ctx context.Context, creds subsonic.Credentials, directoryID string) (smapi.ExtendedMetadata, error) {
	d, err := s.subsonic.DirectoryContent(ctx, creds, directoryID)
	if err != nil {
		return smapi.ExtendedMetadata{}, subsonicFault(err)
	}
	item := s.directoryItem(creds, d.Directory)
	if len(d.Songs) > 0 {
		item = s.directoryAlbumItem(creds, item, d.Songs[0])
	}
	return smapi.ExtendedMetadata{Collection: &item}, nil
}

// track returns the item of the track with the given ID, read from Subsonic as the user in creds.
// Only "track:" + a Subsonic ID is the ID of a track.
func (s *server) track(ctx context.Context, creds subsonic.Credentials, id string) (smapi.MediaMetadata, error) {
	songID, ok := strings.CutPrefix(id, "track:")
	if !ok || songID == "" {
		return smapi.MediaMetadata{}, smapi.ErrItemNotFound
	}
	sg, err := s.subsonic.Song(ctx, creds, songID)
	if err != nil {
		return smapi.MediaMetadata{}, subsonicFault(err)
	}
	return s.trackItem(creds, sg), nil
}
