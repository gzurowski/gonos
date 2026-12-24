package catalog

import (
	"context"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// GetMetadata returns one page of the collection with the given ID.
//
// See: https://docs.sonos.com/docs/getmetadata
func (c *Catalog) GetMetadata(ctx context.Context, id string, index, count int) (smapi.GetMetadataResponse, error) {
	// All Subsonic calls for one page share the same deadline.
	ctx, cancel := context.WithTimeout(ctx, subsonic.RequestTimeout)
	defer cancel()

	l, err := c.listPage(ctx, id, newPageRequest(index, count))
	if err != nil {
		return smapi.GetMetadataResponse{}, err
	}
	return smapi.GetMetadataResponse{Result: l}, nil
}

// GetMetadataRecursive returns one page of the tracks below the item with the given ID.
// Sonos sets the flag "recursive" to get the tracks of an item that it plays as a whole.
// This method skips subdirectories. It handles other collections like GetMetadata.
//
// See: https://docs.sonos.com/docs/getmetadata
func (c *Catalog) GetMetadataRecursive(ctx context.Context, id string, index, count int) (smapi.GetMetadataResponse, error) {
	prefix, directoryID := splitItemID(id)
	if prefix != directoryPrefix {
		return c.GetMetadata(ctx, id, index, count)
	}
	d, err := c.client.DirectoryContent(ctx, c.creds, directoryID)
	if err != nil {
		return smapi.GetMetadataResponse{}, err
	}
	return smapi.GetMetadataResponse{Result: c.trackPage(d.Songs, newPageRequest(index, count))}, nil
}

// GetMediaMetadata returns the track with the given ID.
// The player asks for it when it plays the track.
//
// See: https://docs.sonos.com/docs/getmediametadata
func (c *Catalog) GetMediaMetadata(ctx context.Context, id string) (smapi.GetMediaMetadataResponse, error) {
	songID, ok := ParseTrackID(id)
	if !ok {
		return smapi.GetMediaMetadataResponse{}, smapi.ErrItemNotFound
	}
	item, err := c.track(ctx, songID)
	if err != nil {
		return smapi.GetMediaMetadataResponse{}, err
	}
	return smapi.GetMediaMetadataResponse{Result: item}, nil
}

// GetExtendedMetadata returns the details that the Sonos app shows for an item.
//
// See: https://docs.sonos.com/docs/getextendedmetadata
func (c *Catalog) GetExtendedMetadata(ctx context.Context, id string) (smapi.GetExtendedMetadataResponse, error) {
	item, err := c.extendedItem(ctx, id)
	if err != nil {
		return smapi.GetExtendedMetadataResponse{}, err
	}
	return smapi.GetExtendedMetadataResponse{Result: item}, nil
}

func (c *Catalog) extendedItem(ctx context.Context, id string) (smapi.ExtendedMetadata, error) {
	prefix, value := splitItemID(id)
	switch prefix {
	case artistPrefix:
		return c.extendedArtist(ctx, value)
	case albumPrefix:
		return c.extendedAlbum(ctx, value)
	case directoryPrefix:
		return c.extendedDirectory(ctx, value)
	case trackPrefix:
		item, err := c.track(ctx, value)
		if err != nil {
			return smapi.ExtendedMetadata{}, err
		}
		return smapi.ExtendedMetadata{Metadata: &item}, nil
	}
	return smapi.ExtendedMetadata{}, smapi.ErrItemNotFound
}

// extendedArtist returns the item of the artist with the given Subsonic ID.
func (c *Catalog) extendedArtist(ctx context.Context, artistID string) (smapi.ExtendedMetadata, error) {
	a, err := c.client.Artist(ctx, c.creds, artistID)
	if err != nil {
		return smapi.ExtendedMetadata{}, err
	}
	return smapi.ExtendedMetadata{Collection: new(c.artistItem(a))}, nil
}

// extendedAlbum returns the item of the album with the given Subsonic ID.
func (c *Catalog) extendedAlbum(ctx context.Context, albumID string) (smapi.ExtendedMetadata, error) {
	a, err := c.client.Album(ctx, c.creds, albumID)
	if err != nil {
		return smapi.ExtendedMetadata{}, err
	}
	return smapi.ExtendedMetadata{Collection: new(c.albumItem(a))}, nil
}

// extendedDirectory returns the item of the directory with the given Subsonic ID.
// As in a list below the first level, a directory with tracks of its own is an album.
func (c *Catalog) extendedDirectory(ctx context.Context, directoryID string) (smapi.ExtendedMetadata, error) {
	d, err := c.client.DirectoryContent(ctx, c.creds, directoryID)
	if err != nil {
		return smapi.ExtendedMetadata{}, err
	}
	item := c.directoryItem(d.Directory)
	if len(d.Songs) > 0 {
		item = c.directoryAlbumItem(item, d.Songs[0])
	}
	return smapi.ExtendedMetadata{Collection: &item}, nil
}

func (c *Catalog) track(ctx context.Context, songID string) (smapi.MediaMetadata, error) {
	sg, err := c.client.Song(ctx, c.creds, songID)
	if err != nil {
		return smapi.MediaMetadata{}, err
	}
	return c.trackItem(sg), nil
}
