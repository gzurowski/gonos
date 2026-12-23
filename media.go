package main

import (
	"cmp"
	"strconv"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// artistItems returns one item for each artist.
func (s *server) artistItems(creds subsonic.Credentials, artists []subsonic.Artist) []smapi.MediaCollection {
	items := make([]smapi.MediaCollection, len(artists))
	for i, a := range artists {
		items[i] = s.artistItem(creds, a)
	}
	return items
}

// artistItem returns the item for an artist.
// It opens with the ID "artist:" + the Subsonic ID of the artist.
func (s *server) artistItem(creds subsonic.Credentials, a subsonic.Artist) smapi.MediaCollection {
	return smapi.MediaCollection{
		ID:          "artist:" + a.ID,
		ItemType:    smapi.ItemArtist,
		Title:       a.Name,
		AlbumArtURI: s.artURI(creds, a.CoverArt),
	}
}

// albumItems returns one item for each album.
func (s *server) albumItems(creds subsonic.Credentials, albums []subsonic.Album) []smapi.MediaCollection {
	items := make([]smapi.MediaCollection, len(albums))
	for i, a := range albums {
		items[i] = s.albumItem(creds, a)
	}
	return items
}

// albumItem returns the item for an album.
// It opens with the ID "album:" + the Subsonic ID of the album.
// The cover URL is for the user in creds.
func (s *server) albumItem(creds subsonic.Credentials, a subsonic.Album) smapi.MediaCollection {
	return smapi.MediaCollection{
		ID:          "album:" + a.ID,
		ItemType:    smapi.ItemAlbum,
		Title:       a.Name,
		Artist:      a.Artist,
		ArtistID:    prefixedID("artist:", a.ArtistID),
		CanPlay:     true,
		AlbumArtURI: s.artURI(creds, a.CoverArt),
	}
}

// trackItems returns one item for each song.
func (s *server) trackItems(creds subsonic.Credentials, songs []subsonic.Song) []smapi.MediaMetadata {
	items := make([]smapi.MediaMetadata, len(songs))
	for i, sg := range songs {
		items[i] = s.trackItem(creds, sg)
	}
	return items
}

// trackItem returns the item for a song.
// It has the ID "track:" + the Subsonic ID of the song.
// The cover URL is for the user in creds.
func (s *server) trackItem(creds subsonic.Credentials, sg subsonic.Song) smapi.MediaMetadata {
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
			AlbumArtURI: s.artURI(creds, sg.CoverArt),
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
