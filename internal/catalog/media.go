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

func (c *Catalog) artistItem(a subsonic.Artist) smapi.MediaCollection {
	return smapi.MediaCollection{
		ID:          artistPrefix + a.ID,
		ItemType:    smapi.ItemArtist,
		Title:       a.Name,
		AlbumArtURI: c.artURI(c.creds, a.CoverArt),
	}
}

func (c *Catalog) albumItem(a subsonic.Album) smapi.MediaCollection {
	return smapi.MediaCollection{
		ID:          albumPrefix + a.ID,
		ItemType:    smapi.ItemAlbum,
		Title:       a.Name,
		Artist:      a.Artist,
		ArtistID:    prefixedID(artistPrefix, a.ArtistID),
		CanPlay:     true,
		AlbumArtURI: c.artURI(c.creds, a.CoverArt),
	}
}

func (c *Catalog) trackItem(sg subsonic.Song) smapi.MediaMetadata {
	return smapi.MediaMetadata{
		ID:       trackPrefix + sg.ID,
		ItemType: smapi.ItemTrack,
		Title:    sg.Title,
		MimeType: mimeType(sg),
		Track: smapi.TrackMetadata{
			ArtistID:    prefixedID(artistPrefix, sg.ArtistID),
			Artist:      sg.Artist,
			AlbumID:     prefixedID(albumPrefix, sg.AlbumID),
			Album:       sg.Album,
			Duration:    sg.Duration,
			AlbumArtURI: c.artURI(c.creds, sg.CoverArt),
			TrackNumber: sg.Track,
		},
		Properties: []smapi.Property{{Name: ratingProperty, Value: strconv.Itoa(rating(sg))}},
	}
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
