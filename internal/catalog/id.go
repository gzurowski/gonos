package catalog

import "strings"

// Sonos limits IDs in getMetadata requests. Count bytes so every ID fits.
//
// See: https://docs.sonos.com/docs/getmetadata
const maxIDLength = 128

const (
	albumPrefix       = "album:"
	albumListPrefix   = "albums:"
	artistPrefix      = "artist:"
	directoryPrefix   = "directory:"
	genrePrefix       = "genre:"
	musicFolderPrefix = "musicFolder:"
	playlistPrefix    = "playlist:"
	trackPrefix       = "track:"
	yearPrefix        = "year:"
)

// splitItemID keeps the first colon in the prefix. The value can contain more colons.
func splitItemID(id string) (prefix, value string) {
	i := strings.IndexByte(id, ':')
	if i < 1 || i == len(id)-1 {
		return "", ""
	}
	return id[:i+1], id[i+1:]
}

// ParseTrackID returns the Subsonic song ID from a Sonos track ID.
func ParseTrackID(id string) (string, bool) {
	prefix, songID := splitItemID(id)
	if prefix != trackPrefix {
		return "", false
	}
	return songID, true
}

// Omit optional references when Subsonic supplies no ID.
func prefixedID(prefix, subsonicID string) string {
	if subsonicID == "" {
		return ""
	}
	return prefix + subsonicID
}
