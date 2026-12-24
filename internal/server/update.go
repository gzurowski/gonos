package server

import (
	"time"

	"github.com/gzurowski/gonos/internal/smapi"
)

// getLastUpdate returns the last update times for the catalog and favorites.
// When one of the times changes, the Sonos app reads the data again.
//
// See: https://docs.sonos.com/docs/getlastupdate
func (s *server) getLastUpdate(now time.Time) smapi.GetLastUpdateResponse {
	return smapi.GetLastUpdateResponse{
		Catalog:            s.started.Unix(), // a restart refreshes the lists
		Favorites:          now.Unix(),       // always new, so that the app redraws the heart after a tap
		PollInterval:       60,
		AutoRefreshEnabled: true,
	}
}
