package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// maxReportSize is the largest body of a report that Gonos reads.
// A report names a few tracks, in a few hundred bytes each.
const maxReportSize = 64 << 10

// timePlayedReport is the body of a report that the player sends when a track stops.
type timePlayedReport struct {
	Items []struct {
		// ObjectID is the ID of the item that played, for example "track:42".
		ObjectID string `json:"objectId"`
		// Type is "final" for a play that ended.
		Type                 string `json:"type"`
		DurationPlayedMillis int64  `json:"durationPlayedMillis"`
	} `json:"items"`
}

// handleReport answers POST /report/timePlayed, below the Reporting endpoint of the Sonos portal.
// The player sends the report with the token in the Authorization header.
func (s *server) handleReport(w http.ResponseWriter, r *http.Request) {
	if _, err := s.authorize(bearerToken(r)); err != nil {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	var rep timePlayedReport
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxReportSize)).Decode(&rep); err != nil {
		slog.Warn("bad report", "err", err)
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	// The values come from the player, so the log gets them clipped.
	for _, item := range rep.Items {
		slog.Debug("report", "type", clip(item.Type), "object_id", clip(item.ObjectID), "played_ms", item.DurationPlayedMillis)
	}
	// The player gets status 200 with an empty body.
}
