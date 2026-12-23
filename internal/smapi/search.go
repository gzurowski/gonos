package smapi

import "encoding/xml"

// SearchResponse contains one page of search results.
//
// See: https://docs.sonos.com/docs/search
type SearchResponse struct {
	XMLName xml.Name  `xml:"http://www.sonos.com/Services/1.1 searchResponse"`
	Result  MediaList `xml:"searchResult"`
}
