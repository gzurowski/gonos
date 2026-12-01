package main

import (
	"encoding/xml"

	"github.com/gzurowski/gonos/internal/smapi"
)

// itemType tells the Sonos app what an item is and how to show it.
//
// See: https://docs.sonos.com/docs/smapi-object-types
type itemType string

const (
	itemContainer itemType = "container" // a generic list
	itemAlbumList itemType = "albumList" // albums by different artists
)

// getMetadataResponse represents the response from the getMetadata API.
// It contains one page of a list.
//
// See: https://docs.sonos.com/docs/getmetadata
type getMetadataResponse struct {
	XMLName xml.Name  `xml:"http://www.sonos.com/Services/1.1 getMetadataResponse"`
	Result  mediaList `xml:"getMetadataResult"`
}

// mediaList is one page of a list.
// The Sonos schema fixes the order of the elements, which is the order of the fields.
type mediaList struct {
	Index       int               `xml:"index"` // position of the first item in the whole list
	Count       int               `xml:"count"` // items in this page
	Total       int               `xml:"total"` // items in the whole list
	Collections []mediaCollection `xml:"mediaCollection"`
}

// mediaCollection is an item that the user can open, such as a menu entry.
// The Sonos schema has more elements. These three are the required ones.
type mediaCollection struct {
	ID       string   `xml:"id"`
	ItemType itemType `xml:"itemType"`
	Title    string   `xml:"title"`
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

// getMetadata returns one page of the list with the given ID.
// The only list so far is the root menu.
//
// See: https://docs.sonos.com/docs/getmetadata
func getMetadata(id string, index, count int) (getMetadataResponse, error) {
	if id != "root" { // the ID that Sonos sends for the top level
		return getMetadataResponse{}, smapi.ErrItemNotFound
	}
	return getMetadataResponse{Result: page(rootMenu, index, count)}, nil
}

// page returns the part of items that a request asks for: at most count items
// from index on. Sonos rejects a page with more items than it asked for.
//
// See: https://docs.sonos.com/docs/add-pagination
func page(items []mediaCollection, index, count int) mediaList {
	total := len(items)
	// Both numbers come from the request. They are clamped and never added,
	// so they cannot overflow or reach outside the list.
	index, count = max(index, 0), max(count, 0)
	items = items[min(index, total):]
	items = items[:min(count, len(items))]
	return mediaList{Index: index, Count: len(items), Total: total, Collections: items}
}
