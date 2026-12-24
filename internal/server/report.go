package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
)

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
	if _, ok := s.authorizeHTTP(w, r); !ok {
		return
	}

	rep, err := readReport(r.Body)
	if err != nil {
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

func readReport(r io.Reader) (timePlayedReport, error) {
	// Read the entire body so the server's size limit also covers trailing whitespace.
	data, err := io.ReadAll(r)
	if err != nil {
		return timePlayedReport{}, err
	}
	var rep timePlayedReport
	if err := json.Unmarshal(data, &rep); err != nil {
		return timePlayedReport{}, err
	}
	return rep, nil
}
