package smapi

import "encoding/xml"

// GetLastUpdateResponse tells Sonos when the catalog and favorites changed and when to poll again.
//
// See: https://docs.sonos.com/docs/synchronize-your-service
type GetLastUpdateResponse struct {
	XMLName            xml.Name `xml:"http://www.sonos.com/Services/1.1 getLastUpdateResponse"`
	Catalog            int64    `xml:"getLastUpdateResult>catalog"`
	Favorites          int64    `xml:"getLastUpdateResult>favorites"`
	PollInterval       int      `xml:"getLastUpdateResult>pollInterval"` // seconds
	AutoRefreshEnabled bool     `xml:"getLastUpdateResult>autoRefreshEnabled"`
}
