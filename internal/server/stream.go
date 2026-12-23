package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/gzurowski/gonos/internal/catalog"
	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// streamHeaders are the headers of a Subsonic stream that the player gets.
var streamHeaders = []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"}

// getMediaURI returns the URL of the audio stream of the track with the given ID.
// The URL holds no secret: the player gets the token of this request as a header
// and sends it with each request for the stream.
// The URL starts with the configured public URL, never with a value from the request.
//
// See: https://docs.sonos.com/docs/getmediauri
func (s *server) getMediaURI(token, id string) (smapi.GetMediaURIResponse, error) {
	trackID, ok := catalog.ParseTrackID(id)
	// JoinPath treats dot segments as relative paths.
	if !ok || trackID == "." || trackID == ".." {
		return smapi.GetMediaURIResponse{}, smapi.ErrItemNotFound
	}
	// The ID is escaped, so that it stays one element of the path.
	streamURL := s.url.JoinPath("stream", url.PathEscape(trackID))
	return smapi.GetMediaURIResponse{
		URI:         streamURL.String(),
		HTTPHeaders: []smapi.HTTPHeader{{Name: "authorization", Value: token}},
	}, nil
}

// handleStream answers GET and HEAD /stream/{id}, the URL that getMediaURI hands out.
// It sends the song from Subsonic to the player.
func (s *server) handleStream(w http.ResponseWriter, r *http.Request) {
	creds, ok := s.authorizeHTTP(w, r)
	if !ok {
		return
	}

	id := r.PathValue("id")
	// The context of the request stops the call to Subsonic when the player goes away.
	resp, err := s.subsonic.Stream(r.Context(), creds, id, r.Header.Get("Range"))
	if err != nil {
		slog.Warn("stream failed", "err", err)
		status := subsonicErrorStatus(err)
		if status == http.StatusUnauthorized {
			writeUnauthorized(w)
			return
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	defer resp.Body.Close()

	for _, name := range streamHeaders {
		if v := resp.Header.Get(name); v != "" {
			w.Header().Set(name, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	// A 416 answer has no audio.
	if resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		// In the background, so that the song does not wait for the call.
		// WithoutCancel: a short answer ends the request before the call is done.
		go s.reportNowPlaying(context.WithoutCancel(r.Context()), creds, id)
	}
	// io.Copy moves the song in small pieces, so it is never in memory as a whole.
	if _, err := io.Copy(w, resp.Body); err != nil {
		// Not a warning: a player that skips a song closes the connection.
		slog.Debug("stream stopped", "err", err)
	}
}

// reportNowPlaying tells Subsonic that the user plays the song.
func (s *server) reportNowPlaying(ctx context.Context, creds subsonic.Credentials, songID string) {
	if err := s.subsonic.NowPlaying(ctx, creds, songID); err != nil {
		slog.Warn("now playing failed", "err", err)
	}
}

// subsonicErrorStatus returns the HTTP status that the caller of /stream or /art gets
// for an error of the Subsonic client.
//
// See: https://opensubsonic.github.io/docs/responses/error/
func subsonicErrorStatus(err error) int {
	e, ok := errors.AsType[*subsonic.Error](err)
	if !ok {
		return http.StatusBadGateway
	}
	switch e.Code {
	case subsonic.CodeWrongCredentials:
		return http.StatusUnauthorized
	case subsonic.CodeNotFound:
		return http.StatusNotFound
	}
	return http.StatusBadGateway
}
