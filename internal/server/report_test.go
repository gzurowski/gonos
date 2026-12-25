package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHandleReport(t *testing.T) {
	// Not a final report, so that gonos does not call Subsonic.
	const report = `{"items":[{"objectId":"track:42","type":"update","durationPlayedMillis":45000}]}`
	atLimit := report + strings.Repeat(" ", maxRequestSize-len(report))
	tests := []struct {
		name          string
		authorization string
		body          string
		want          int
	}{
		{"report", storedToken, report, http.StatusOK},
		{"token with the Bearer scheme", "Bearer " + storedToken, report, http.StatusOK},
		{"no token", "", report, http.StatusUnauthorized},
		{"bad token", "not-a-token", report, http.StatusUnauthorized},
		{"no token and invalid JSON", "", "items", http.StatusUnauthorized},
		{"no JSON", storedToken, "items", http.StatusBadRequest},
		{"two reports", storedToken, report + report, http.StatusBadRequest},
		{"trailing text", storedToken, report + " extra", http.StatusBadRequest},
		{"body at the limit", storedToken, atLimit, http.StatusOK},
		{"trailing space over the limit", storedToken, atLimit + " ", http.StatusBadRequest},
		{"body over the limit", storedToken, `{"items":[` + strings.Repeat(" ", maxRequestSize) + `]}`, http.StatusBadRequest},
	}
	s := newTestServer(t, "https://gonos.example.com")
	s.tokens = newTestTokenSealer(t, 1)
	h := s.handler()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/report/timePlayed", strings.NewReader(tt.body))
			if tt.authorization != "" {
				req.Header.Set("Authorization", tt.authorization)
			}

			// Act
			h.ServeHTTP(rec, req)

			// Assert
			if rec.Code != tt.want {
				t.Errorf("status %d, want %d", rec.Code, tt.want)
			}
			if tt.want == http.StatusOK && rec.Body.Len() != 0 {
				t.Errorf("body = %q, want an empty body", rec.Body)
			}
			if tt.want == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("WWW-Authenticate = %q, want %q", rec.Header().Get("WWW-Authenticate"), "Bearer")
			}
		})
	}
}

// newScrobbleServer returns a Subsonic server on which each song is 90 seconds long.
// It does not know the song "missing". It adds the query of each scrobble to scrobbles.
func newScrobbleServer(t *testing.T, scrobbles *[]url.Values) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		switch {
		case r.URL.Path == "/rest/scrobble":
			*scrobbles = append(*scrobbles, query)
			io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
		case query.Get("id") == "missing":
			io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"not found"}}}`)
		default:
			io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","song":{"id":"42","duration":90}}}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestReportPlay(t *testing.T) {
	tests := []struct {
		name     string
		item     reportItem
		wantTime string // the start of the play, or empty if Subsonic gets no scrobble
	}{
		{"half of the track", reportItem{ObjectID: "track:42", Type: "final", DurationPlayedMillis: 45000, TimeSincePlaybackMillis: 45200}, "954800"},
		{"play with a pause", reportItem{ObjectID: "track:42", Type: "final", DurationPlayedMillis: 45000, TimeSincePlaybackMillis: 645000}, "355000"},
		{"no time since the start", reportItem{ObjectID: "track:42", Type: "final", DurationPlayedMillis: 45000}, "955000"},
		{"less than half of the track", reportItem{ObjectID: "track:42", Type: "final", DurationPlayedMillis: 44999, TimeSincePlaybackMillis: 645000}, ""},
		{"play that goes on", reportItem{ObjectID: "track:42", Type: "update", DurationPlayedMillis: 45000}, ""},
		{"media URL", reportItem{MediaURL: "x-sonos-http:track%3a42.mp3?sid=253&flags=32800&sn=46", Type: "final", DurationPlayedMillis: 45000}, "955000"},
		{"media URL without an extension", reportItem{MediaURL: "x-sonosapi-hls-static:track%3a42?sid=253", Type: "final", DurationPlayedMillis: 45000}, "955000"},
		{"media URL without a track", reportItem{MediaURL: "x-sonos-http:album%3a42.mp3?sid=253", Type: "final", DurationPlayedMillis: 45000}, ""},
		{"not a track", reportItem{ObjectID: "album:42", Type: "final", DurationPlayedMillis: 45000}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var scrobbles []url.Values
			srv := newScrobbleServer(t, &scrobbles)
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			err := s.reportPlay(t.Context(), testCreds, tt.item, time.UnixMilli(1_000_000))

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantTime == "" {
				if len(scrobbles) != 0 {
					t.Errorf("scrobbles = %v, want none", scrobbles)
				}
				return
			}
			if len(scrobbles) != 1 {
				t.Fatalf("got %d scrobbles, want 1", len(scrobbles))
			}
			got := scrobbles[0]
			if got.Get("id") != "42" || got.Get("submission") != "true" || got.Get("time") != tt.wantTime {
				t.Errorf("scrobble = %v, want the song 42 with submission=true and time=%s", got, tt.wantTime)
			}
		})
	}
}

func TestHandleReportContinuesAfterFailure(t *testing.T) {
	// Arrange: Subsonic does not know the first song
	const report = `{"items":[
		{"objectId":"track:missing","type":"final","durationPlayedMillis":45000},
		{"mediaUrl":"x-sonos-http:track%3a42.mp3?sid=253","type":"final","durationPlayedMillis":45000}]}`
	var scrobbles []url.Values
	srv := newScrobbleServer(t, &scrobbles)
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL), tokens: newTestTokenSealer(t, 1)}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/report/timePlayed", strings.NewReader(report))
	req.Header.Set("Authorization", storedToken)

	// Act
	s.routes().ServeHTTP(rec, req)

	// Assert: the second song is scrobbled, as the user in the token
	if rec.Code != http.StatusOK {
		t.Errorf("status %d, want %d", rec.Code, http.StatusOK)
	}
	var got []string
	for _, query := range scrobbles {
		got = append(got, query.Get("u")+" "+query.Get("id"))
	}
	if want := []string{"bob 42"}; !slices.Equal(got, want) {
		t.Errorf("scrobbles = %q, want %q", got, want)
	}
}

func TestCountsAsPlay(t *testing.T) {
	tests := []struct {
		name   string
		length time.Duration
		played time.Duration
		want   bool
	}{
		{"track of 30 seconds", 30 * time.Second, 30 * time.Second, false},
		{"track over 30 seconds", 31 * time.Second, 31 * time.Second, true},
		{"half of the track", 3 * time.Minute, 90 * time.Second, true},
		{"less than half of the track", 3 * time.Minute, 89 * time.Second, false},
		{"4 minutes of a long track", 20 * time.Minute, 4 * time.Minute, true},
		{"less than 4 minutes of a long track", 20 * time.Minute, 239 * time.Second, false},
		// Subsonic can leave out the length of a song.
		{"track of unknown length", 0, 5 * time.Minute, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := countsAsPlay(tt.length, tt.played); got != tt.want {
				t.Errorf("countsAsPlay(%v, %v) = %v, want %v", tt.length, tt.played, got, tt.want)
			}
		})
	}
}
