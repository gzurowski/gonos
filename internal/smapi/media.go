package smapi

// ItemType tells the Sonos app how to display an item.
//
// See: https://docs.sonos.com/docs/smapi-object-types
type ItemType string

const (
	ItemContainer ItemType = "container" // a generic list
	ItemAlbumList ItemType = "albumList" // albums by different artists
	ItemArtist    ItemType = "artist"
	ItemAlbum     ItemType = "album"
	ItemPlaylist  ItemType = "playlist"
	ItemTrack     ItemType = "track"
	ItemSearch    ItemType = "search" // a category in the search menu
)

// MediaList holds one page of tracks and collections.
// Sonos requires index, count and total first, in that order.
// Tracks precede collections so their positions match the recursive playback list.
type MediaList struct {
	Index       int               `xml:"index"` // position of the first item in the whole list
	Count       int               `xml:"count"` // items in this page
	Total       int               `xml:"total"` // items in the whole list
	Metadata    []MediaMetadata   `xml:"mediaMetadata"`
	Collections []MediaCollection `xml:"mediaCollection"`
}

// MediaCollection describes an item that the user can open, such as an album.
// Sonos requires the first three fields.
type MediaCollection struct {
	ID       string   `xml:"id"`
	ItemType ItemType `xml:"itemType"`
	Title    string   `xml:"title"`
	Artist   string   `xml:"artist,omitempty"`
	ArtistID string   `xml:"artistId,omitempty"`
	// If CanScroll is true, Sonos can request the position of each letter in the collection.
	//
	// See: https://docs.sonos.com/docs/getscrollindices
	CanScroll bool `xml:"canScroll,omitempty"`
	// If CanPlay is true, Sonos can request all tracks in the collection for playback.
	CanPlay bool `xml:"canPlay,omitempty"`
	// See: https://docs.sonos.com/docs/add-album-art
	AlbumArtURI string `xml:"albumArtURI,omitempty"`
}

// MediaMetadata describes an item that the user can play.
type MediaMetadata struct {
	ID       string        `xml:"id"`
	ItemType ItemType      `xml:"itemType"`
	Title    string        `xml:"title"`
	MimeType string        `xml:"mimeType"`
	Track    TrackMetadata `xml:"trackMetadata"`
	// Sonos groups all properties that can change under one dynamic element.
	Properties []Property `xml:"dynamic>property"`
}

// Property is a value with a name, such as the rating of a track.
type Property struct {
	Name  string `xml:"name"`
	Value string `xml:"value"`
}

// TrackMetadata holds the optional details of a track.
type TrackMetadata struct {
	// ArtistID and AlbumID let the Sonos app offer the artist and the album of the track.
	//
	// See: https://docs.sonos.com/sonos-demo/docs/album-artist
	ArtistID string `xml:"artistId,omitempty"`
	Artist   string `xml:"artist,omitempty"`
	AlbumID  string `xml:"albumId,omitempty"`
	Album    string `xml:"album,omitempty"`
	// Duration is the length of the track in seconds.
	Duration    int    `xml:"duration,omitempty"`
	AlbumArtURI string `xml:"albumArtURI,omitempty"`
	TrackNumber int    `xml:"trackNumber,omitempty"`
}
