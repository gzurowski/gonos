package main

import (
	"encoding/xml"
	"time"
)

// getLastUpdateResponse represents the response from the getLastUpdate API.
// It contains the last update times for the catalog and favorites,
// as well as the poll interval and auto-refresh status.
//
// See: https://docs.sonos.com/docs/synchronize-your-service
type getLastUpdateResponse struct {
	XMLName            xml.Name `xml:"http://www.sonos.com/Services/1.1 getLastUpdateResponse"`
	Catalog            int64    `xml:"getLastUpdateResult>catalog"`
	Favorites          int64    `xml:"getLastUpdateResult>favorites"`
	PollInterval       int      `xml:"getLastUpdateResult>pollInterval"` // seconds
	AutoRefreshEnabled bool     `xml:"getLastUpdateResult>autoRefreshEnabled"`
}

// getLastUpdate returns the last update times for the catalog and favorites.
// now is the current time used to determine the last update for favorites.
//
// See: https://docs.sonos.com/docs/getlastupdate
func (s *server) getLastUpdate(now time.Time) getLastUpdateResponse {
	return getLastUpdateResponse{
		Catalog:            s.started.Unix(),
		Favorites:          now.Unix(),
		PollInterval:       60,
		AutoRefreshEnabled: true,
	}
}
