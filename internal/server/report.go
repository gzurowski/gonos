package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/gzurowski/gonos/internal/catalog"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// timePlayedReport is the body of a report that the player sends when a track stops.
//
// See: https://docs.sonos.com/docs/add-reporting
type timePlayedReport struct {
	Items []reportItem `json:"items"`
}

// reportItem describes one play, in version 2.1 of the report.
//
// See: https://docs.sonos.com/reference/v21-item-attributes
type reportItem struct {
	// ObjectID is the ID of the item that played, for example "track:42".
	// The docs promise it for every SMAPI item, but players can leave it out.
	ObjectID string `json:"objectId"`
	// MediaURL is the internal Sonos URI of the item, for example "x-sonos-http:track%3a42.mp3?sid=253".
	MediaURL string `json:"mediaUrl"`
	// Type is "final" for a play that ended.
	Type string `json:"type"`
	// DurationPlayedMillis leaves out pauses.
	DurationPlayedMillis int64 `json:"durationPlayedMillis"`
	// TimeSincePlaybackMillis is the time from the start of the play to the report, with pauses.
	TimeSincePlaybackMillis int64 `json:"timeSincePlaybackMillis"`
}

// handleReport answers POST /report/timePlayed, below the Reporting endpoint of the Sonos portal.
// The player sends the report with the token in the Authorization header.
func (s *server) handleReport(w http.ResponseWriter, r *http.Request) {
	arrived := time.Now()
	creds, ok := s.authorizeHTTP(w, r)
	if !ok {
		return
	}

	rep, err := readReport(r.Body)
	if err != nil {
		slog.Warn("bad report", "err", err)
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	// WithoutCancel: a play counts even if the player does not wait for the answer.
	ctx := context.WithoutCancel(r.Context())
	for _, item := range rep.Items {
		// The values come from the player, so the log gets them clipped.
		slog.Debug("report",
			"type", clip(item.Type),
			"object_id", clip(item.ObjectID),
			"media_url", clip(item.MediaURL),
			"played_ms", item.DurationPlayedMillis,
			"since_start_ms", item.TimeSincePlaybackMillis)
		if err := s.reportPlay(ctx, creds, item, arrived); err != nil {
			slog.Warn("scrobble failed", "err", err)
		}
	}
	// The player gets status 200 with an empty body, even after a failed scrobble:
	// if it sent the report again, Subsonic could count a play twice.
}

// reportPlay tells Subsonic about the play in item, if the play ended and counts.
// arrived is the time when the report arrived.
func (s *server) reportPlay(ctx context.Context, creds subsonic.Credentials, item reportItem, arrived time.Time) error {
	if item.Type != "final" {
		return nil
	}
	songID, ok := item.songID()
	if !ok {
		return nil
	}

	song, err := s.subsonic.Song(ctx, creds, songID)
	if err != nil {
		return err
	}
	length := time.Duration(song.Duration) * time.Second
	played := time.Duration(item.DurationPlayedMillis) * time.Millisecond
	if !countsAsPlay(length, played) {
		return nil
	}
	// max: a report without the time since the start still gives a usable start.
	sinceStart := max(played, time.Duration(item.TimeSincePlaybackMillis)*time.Millisecond)
	return s.subsonic.Scrobble(ctx, creds, songID, arrived.Add(-sinceStart))
}

// songID returns the Subsonic ID of the track that played.
// The docs show the ID in MediaURL only in examples, so ObjectID comes first.
//
// See: https://docs.sonos.com/reference/v21-item-attributes
func (i reportItem) songID() (string, bool) {
	if i.ObjectID != "" {
		return catalog.ParseTrackID(i.ObjectID)
	}
	u, err := url.Parse(i.MediaURL)
	if err != nil {
		return "", false
	}
	// The part after the scheme has no slashes, so url.Parse puts it in Opaque, still escaped.
	id, err := url.PathUnescape(u.Opaque)
	if err != nil {
		return "", false
	}
	// The player can add a file extension to the ID.
	return catalog.ParseTrackID(strings.TrimSuffix(id, path.Ext(id)))
}

// countsAsPlay applies the rule of Last.fm and ListenBrainz: the track is longer than 30 seconds,
// and it played for half its length or for 4 minutes, whichever comes first.
//
// See: https://www.last.fm/api/scrobbling
func countsAsPlay(length, played time.Duration) bool {
	if length <= 30*time.Second {
		return false
	}
	return played >= min(length/2, 4*time.Minute)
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
