package main

import (
	"context"
	"encoding/xml"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
)

// maxPageSize is the largest page that Sonos S2 accepts.
//
// See: https://docs.sonos.com/docs/add-pagination
const maxPageSize = 100

// itemType tells the Sonos app what an item is and how to show it.
//
// See: https://docs.sonos.com/docs/smapi-object-types
type itemType string

const (
	itemContainer itemType = "container" // a generic list
	itemAlbumList itemType = "albumList" // albums by different artists
	itemArtist    itemType = "artist"    // an artist, which opens their albums
	itemAlbum     itemType = "album"     // an album, which opens its tracks
	itemTrack     itemType = "track"     // a track, which can be played
)

// getMetadataResponse represents the response from the getMetadata API.
// It contains one page of a list.
//
// See: https://docs.sonos.com/docs/getmetadata
type getMetadataResponse struct {
	XMLName xml.Name  `xml:"http://www.sonos.com/Services/1.1 getMetadataResponse"`
	Result  mediaList `xml:"getMetadataResult"`
}

// mediaList is one page of a list. Its items are containers, tracks, or both.
// The Sonos schema fixes the order of the elements, which is the order of the fields.
type mediaList struct {
	Index       int               `xml:"index"` // position of the first item in the whole list
	Count       int               `xml:"count"` // items in this page
	Total       int               `xml:"total"` // items in the whole list
	Collections []mediaCollection `xml:"mediaCollection"`
	Metadata    []mediaMetadata   `xml:"mediaMetadata"`
}

// mediaCollection is an item that the user can open, such as a menu entry.
// The Sonos schema has more elements. These three are the required ones.
type mediaCollection struct {
	ID       string   `xml:"id"`
	ItemType itemType `xml:"itemType"`
	Title    string   `xml:"title"`
}

// mediaMetadata is an item that the user can play, such as a track.
// The Sonos schema has more elements. These five are the required ones.
type mediaMetadata struct {
	ID       string   `xml:"id"`
	ItemType itemType `xml:"itemType"`
	Title    string   `xml:"title"`
	// MimeType is the format of the audio, such as 'audio/flac'.
	MimeType string        `xml:"mimeType"`
	Track    trackMetadata `xml:"trackMetadata"`
}

// trackMetadata describes a track.
// The Sonos schema leaves all elements optional.
type trackMetadata struct {
	Artist string `xml:"artist,omitempty"`
	Album  string `xml:"album,omitempty"`
	// Duration is the length of the track in seconds.
	Duration    int `xml:"duration,omitempty"`
	TrackNumber int `xml:"trackNumber,omitempty"`
}

// rootMenu is the list that Sonos shows when the user opens gonos.
// The part of an ID after "albums:" is a list type of the Subsonic call getAlbumList2.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbumlist2/
var rootMenu = []mediaCollection{
	{ID: "artists", ItemType: itemContainer, Title: "Artists"},
	{ID: "albums:alphabeticalByName", ItemType: itemAlbumList, Title: "Albums"},
	{ID: "albums:random", ItemType: itemAlbumList, Title: "Random"},
	{ID: "albums:starred", ItemType: itemAlbumList, Title: "Favourites"},
	{ID: "albums:highest", ItemType: itemAlbumList, Title: "Top Rated"},
	{ID: "albums:newest", ItemType: itemAlbumList, Title: "Recently Added"},
	{ID: "albums:recent", ItemType: itemAlbumList, Title: "Recently Played"},
	{ID: "albums:frequent", ItemType: itemAlbumList, Title: "Most Played"},
	{ID: "playlists", ItemType: itemContainer, Title: "Playlists"},
	{ID: "genres", ItemType: itemContainer, Title: "Genres"},
}

// getMetadata returns one page of the list with the given ID,
// read from Subsonic as the user in creds.
//
// See: https://docs.sonos.com/docs/getmetadata
func (s *server) getMetadata(ctx context.Context, creds credentials, id string, index, count int) (getMetadataResponse, error) {
	l, err := s.list(ctx, creds, id)
	if err != nil {
		return getMetadataResponse{}, subsonicFault(err)
	}
	return getMetadataResponse{Result: page(l, index, count)}, nil
}

// list returns the whole list with the given ID.
// Only its items are set: page adds the numbers.
func (s *server) list(ctx context.Context, creds credentials, id string) (mediaList, error) {
	switch id {
	case "root":
		return mediaList{Collections: rootMenu}, nil
	case "artists":
		return s.artistList(ctx, creds)
	}
	if artistID, ok := strings.CutPrefix(id, "artist:"); ok && artistID != "" {
		return s.artistAlbumList(ctx, creds, artistID)
	}
	if albumID, ok := strings.CutPrefix(id, "album:"); ok && albumID != "" {
		return s.albumTrackList(ctx, creds, albumID)
	}
	return mediaList{}, smapi.ErrItemNotFound
}

// artistList returns the artists of the user.
// Each one opens with the ID "artist:" + its Subsonic ID.
// Subsonic has no pages for artists, so every page reads the whole list.
func (s *server) artistList(ctx context.Context, creds credentials) (mediaList, error) {
	artists, err := s.subsonic.artists(ctx, creds)
	if err != nil {
		return mediaList{}, err
	}
	items := make([]mediaCollection, len(artists))
	for i, a := range artists {
		items[i] = mediaCollection{ID: "artist:" + a.ID, ItemType: itemArtist, Title: a.Name}
	}
	return mediaList{Collections: items}, nil
}

// artistAlbumList returns the albums of the artist with the given Subsonic ID.
// Each one opens with the ID "album:" + its Subsonic ID.
func (s *server) artistAlbumList(ctx context.Context, creds credentials, artistID string) (mediaList, error) {
	albums, err := s.subsonic.artistAlbums(ctx, creds, artistID)
	if err != nil {
		return mediaList{}, err
	}
	items := make([]mediaCollection, len(albums))
	for i, a := range albums {
		items[i] = mediaCollection{ID: "album:" + a.ID, ItemType: itemAlbum, Title: a.Name}
	}
	return mediaList{Collections: items}, nil
}

// albumTrackList returns the tracks of the album with the given Subsonic ID.
// Each one has the ID "track:" + its Subsonic ID.
func (s *server) albumTrackList(ctx context.Context, creds credentials, albumID string) (mediaList, error) {
	songs, err := s.subsonic.albumSongs(ctx, creds, albumID)
	if err != nil {
		return mediaList{}, err
	}
	items := make([]mediaMetadata, len(songs))
	for i, sg := range songs {
		items[i] = mediaMetadata{
			ID:       "track:" + sg.ID,
			ItemType: itemTrack,
			Title:    sg.Title,
			MimeType: sg.ContentType,
			Track:    trackMetadata{Artist: sg.Artist, Album: sg.Album, Duration: sg.Duration, TrackNumber: sg.Track},
		}
	}
	return mediaList{Metadata: items}, nil
}

// page returns the part of the list l that a request asks for: at most count items
// from index on, and never more than maxPageSize. Containers count before tracks,
// which is the order they are sent in.
// Sonos rejects a page with more items than it asked for.
//
// See: https://docs.sonos.com/docs/add-pagination
func page(l mediaList, index, count int) mediaList {
	containers, tracks := len(l.Collections), len(l.Metadata)
	// Both numbers come from the request. They are clamped and never added,
	// so they cannot overflow or reach outside the list.
	index, count = max(index, 0), min(max(count, 0), maxPageSize)
	l.Collections = window(l.Collections, index, count)
	l.Metadata = window(l.Metadata, max(index-containers, 0), count-len(l.Collections))
	l.Index, l.Count, l.Total = index, len(l.Collections)+len(l.Metadata), containers+tracks
	return l
}

// window returns at most count of the items, from index on.
func window[T any](items []T, index, count int) []T {
	items = items[min(index, len(items)):]
	return items[:min(count, len(items))]
}
