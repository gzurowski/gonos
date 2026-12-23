package catalog

import (
	"testing"

	"github.com/gzurowski/gonos/internal/subsonic"
)

func TestTrackItemMimeType(t *testing.T) {
	c := &Catalog{artURI: testArtURI}
	tests := []struct {
		name string
		song subsonic.Song
		want string
	}{
		{"type of the file", subsonic.Song{ContentType: "audio/mpeg"}, "audio/mpeg"},
		{"type of the converted stream", subsonic.Song{ContentType: "audio/flac", TranscodedContentType: "audio/mpeg"}, "audio/mpeg"},
		{"other name for FLAC", subsonic.Song{ContentType: "audio/x-flac"}, "audio/flac"},
		{"other name for Ogg", subsonic.Song{ContentType: "audio/ogg"}, "application/ogg"},
		{"converted stream with another name", subsonic.Song{ContentType: "audio/flac", TranscodedContentType: "audio/ogg"}, "application/ogg"},
		{"type that Sonos does not list", subsonic.Song{ContentType: "audio/x-wav"}, "audio/x-wav"},
		{"no type", subsonic.Song{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := c.trackItem(tt.song).MimeType

			// Assert
			if got != tt.want {
				t.Errorf("mimeType = %q, want %q", got, tt.want)
			}
		})
	}
}
