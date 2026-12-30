package subsonic

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestSong(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","song":`+
			`{"id":"tr-2","title":"English Civil War","isDir":false,"album":"Give 'Em Enough Rope","albumId":"al-1","artist":"The Clash","artistId":"ar-1",`+
			`"track":2,"duration":215,"suffix":"flac","contentType":"audio/flac","transcodedSuffix":"mp3","transcodedContentType":"audio/mpeg",`+
			`"starred":"2026-11-30T19:05:11Z","coverArt":"tr-2"}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	sg, err := c.Song(t.Context(), testCreds, "tr-2")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/getSong"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if id := got.Query().Get("id"); id != "tr-2" {
		t.Errorf("id = %q, want %q", id, "tr-2")
	}
	want := Song{
		ID: "tr-2", Title: "English Civil War", Artist: "The Clash", Album: "Give 'Em Enough Rope", ArtistID: "ar-1", AlbumID: "al-1",
		Track: 2, Duration: 215, ContentType: "audio/flac", TranscodedContentType: "audio/mpeg", Starred: "2026-11-30T19:05:11Z",
		CoverArt: "tr-2",
	}
	if sg != want {
		t.Errorf("song = %+v, want %+v", sg, want)
	}
}

func TestSongRejectsEmptyResponse(t *testing.T) {
	// Arrange: an answer that is not an error and has no song
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	_, err := c.Song(t.Context(), testCreds, "tr-2")

	// Assert
	if err == nil {
		t.Error("err = nil, want an error")
	}
}

// starCalls are the two calls that change the star of a song.
var starCalls = []struct {
	endpoint string
	call     func(*Client, context.Context, Credentials, string) error
}{
	{"star", (*Client).Star},
	{"unstar", (*Client).Unstar},
}

func TestStarCalls(t *testing.T) {
	for _, tt := range starCalls {
		t.Run(tt.endpoint, func(t *testing.T) {
			// Arrange
			var got *url.URL
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.URL
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			err := tt.call(c, t.Context(), testCreds, "tr-7")

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/" + tt.endpoint; got.Path != want {
				t.Errorf("path = %q, want %q", got.Path, want)
			}
			if want := "c=gonos&f=json&id=tr-7&s=def&t=abc&u=bob&v=1.16.1"; got.RawQuery != want {
				t.Errorf("query = %q, want %q", got.RawQuery, want)
			}
		})
	}
}

func TestStarCallsError(t *testing.T) {
	// Arrange: a server that does not know the song
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":70,"message":"Song not found"}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	for _, tt := range starCalls {
		t.Run(tt.endpoint, func(t *testing.T) {
			// Act
			err := tt.call(c, t.Context(), testCreds, "tr-7")

			// Assert: the caller learns that the star did not change
			if e, ok := errors.AsType[*Error](err); !ok || e.Code != CodeNotFound {
				t.Errorf("error = %v, want Subsonic error code %d", err, CodeNotFound)
			}
		})
	}
}
