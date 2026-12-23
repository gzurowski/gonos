package subsonic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

// streamStatuses are the HTTP statuses of a stream that a player can use.
var streamStatuses = []int{
	http.StatusOK,                           // The whole song
	http.StatusPartialContent,               // A part of the song
	http.StatusRequestedRangeNotSatisfiable, // A range that the song does not have
}

// Stream opens the audio stream of the song with the given ID.
// byteRange is the value of a Range header, or empty for the whole song.
// The caller must close the body of the response.
// The call has no time limit, because a song plays longer than RequestTimeout.
//
// See: https://opensubsonic.github.io/docs/endpoints/stream/
func (c *Client) Stream(ctx context.Context, creds Credentials, songID, byteRange string) (*http.Response, error) {
	req, err := c.newRequest(ctx, creds, "stream", url.Values{"id": {songID}})
	if err != nil {
		return nil, fmt.Errorf("subsonic stream: %w", err)
	}

	// Ask the server to send the audio as-is, without any content encoding/compression.
	req.Header.Set("Accept-Encoding", "identity")
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("subsonic stream: %w", withoutURL(err))
	}
	if !slices.Contains(streamStatuses, resp.StatusCode) {
		resp.Body.Close()
		return nil, fmt.Errorf("subsonic stream: HTTP status %s", resp.Status)
	}
	// Servers report an error with status 200 and a JSON document in place of the audio.
	if isJSON(resp.Header) {
		defer resp.Body.Close()
		if _, err := decodeResponse(resp.Body); err != nil {
			return nil, fmt.Errorf("subsonic stream: %w", err)
		}
		return nil, errors.New("subsonic stream: JSON document in place of audio")
	}
	return resp, nil
}

// NowPlaying tells the server that the user plays the song with the given ID.
// submission=false makes it a "now playing" notification, not a finished play.
//
// See: https://opensubsonic.github.io/docs/endpoints/scrobble/
func (c *Client) NowPlaying(ctx context.Context, creds Credentials, songID string) error {
	urlValues := url.Values{"id": {songID}, "submission": {"false"}}
	_, err := c.get(ctx, creds, "scrobble", urlValues)
	return err
}

// Scrobble tells the server that the user played the song with the given ID, from playedAt on.
// submission=true makes it a finished play: the server counts it and can pass it on, for example to Last.fm.
// Without the time, Gonic takes the time of the call, which is the end of the play.
//
// See: https://opensubsonic.github.io/docs/endpoints/scrobble/
func (c *Client) Scrobble(ctx context.Context, creds Credentials, songID string, playedAt time.Time) error {
	urlValues := url.Values{
		"id":         {songID},
		"submission": {"true"},
		"time":       {strconv.FormatInt(playedAt.UnixMilli(), 10)},
	}
	_, err := c.get(ctx, creds, "scrobble", urlValues)
	return err
}
