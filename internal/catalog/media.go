package catalog

import (
	"cmp"
	"strconv"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

func mapItems[T, U any](items []T, item func(T) U) []U {
	mapped := make([]U, len(items))
	for i, v := range items {
		mapped[i] = item(v)
	}
	return mapped
}

// artistItem returns the item for an artist.
// It opens with the ID "artist:" + the Subsonic ID of the artist.
func (c *Catalog) artistItem(a subsonic.Artist) smapi.MediaCollection {
	return smapi.MediaCollection{
		ID:          "artist:" + a.ID,
		ItemType:    smapi.ItemArtist,
		Title:       a.Name,
		AlbumArtURI: c.artURI(c.creds, a.CoverArt),
	}
}

// albumItem returns the item for an album.
// It opens with the ID "album:" + the Subsonic ID of the album.
func (c *Catalog) albumItem(a subsonic.Album) smapi.MediaCollection {
	return smapi.MediaCollection{
		ID:          "album:" + a.ID,
		ItemType:    smapi.ItemAlbum,
		Title:       a.Name,
		Artist:      a.Artist,
		ArtistID:    prefixedID("artist:", a.ArtistID),
		CanPlay:     true,
		AlbumArtURI: c.artURI(c.creds, a.CoverArt),
	}
}

// trackItem returns the item for a song.
// It has the ID "track:" + the Subsonic ID of the song.
func (c *Catalog) trackItem(sg subsonic.Song) smapi.MediaMetadata {
	return smapi.MediaMetadata{
		ID:       "track:" + sg.ID,
		ItemType: smapi.ItemTrack,
		Title:    sg.Title,
		MimeType: mimeType(sg),
		Track: smapi.TrackMetadata{
			ArtistID:    prefixedID("artist:", sg.ArtistID),
			Artist:      sg.Artist,
			AlbumID:     prefixedID("album:", sg.AlbumID),
			Album:       sg.Album,
			Duration:    sg.Duration,
			AlbumArtURI: c.artURI(c.creds, sg.CoverArt),
			TrackNumber: sg.Track,
		},
		Properties: []smapi.Property{{Name: ratingProperty, Value: strconv.Itoa(rating(sg))}},
	}
}

// prefixedID returns the prefix + the Subsonic ID of an item.
// Without a Subsonic ID it returns "", because the prefix alone is the ID of no item.
func prefixedID(prefix, subsonicID string) string {
	if subsonicID == "" {
		return ""
	}
	return prefix + subsonicID
}

// sonosMimeTypes maps a type that a Subsonic server sends to the name
// that Sonos lists for the same format.
//
// See: https://docs.sonos.com/docs/supported-audio-formats
var sonosMimeTypes = map[string]string{
	"audio/x-flac": "audio/flac",
	"audio/ogg":    "application/ogg",
}

// mimeType returns the type of the audio that the player gets for a song.
func mimeType(sg subsonic.Song) string {
	// A song that Subsonic converts has the type of the stream in TranscodedContentType.
	t := cmp.Or(sg.TranscodedContentType, sg.ContentType)
	if name, ok := sonosMimeTypes[t]; ok {
		return name
	}
	return t
}
