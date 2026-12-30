package subsonic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/gzurowski/gonos/internal/subsonic/subsonictest"
)

func TestAlbum(t *testing.T) {
	// Arrange: an album with a song, which has its own ID
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"id":"al-1","name":"Give 'Em Enough Rope","artist":"The Clash","artistId":"ar-1","songCount":1,"song":[`+
			`{"id":"tr-1","title":"Safe European Home"}]}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	a, err := c.Album(t.Context(), testCreds, "al-1")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/getAlbum"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if id := got.Query().Get("id"); id != "al-1" {
		t.Errorf("id = %q, want %q", id, "al-1")
	}
	if want := (Album{ID: "al-1", Name: "Give 'Em Enough Rope", Artist: "The Clash", ArtistID: "ar-1"}); a != want {
		t.Errorf("album = %+v, want %+v", a, want)
	}
}

func TestAlbumRejectsEmptyResponse(t *testing.T) {
	// Arrange: an answer that is not an error and has no album
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	_, err := c.Album(t.Context(), testCreds, "al-1")

	// Assert
	if err == nil {
		t.Error("err = nil, want an error")
	}
}

func TestAlbumSongs(t *testing.T) {
	// Arrange
	var got *url.URL
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","album":{"id":"al-1","name":"Give 'Em Enough Rope","songCount":2,"song":[`+
			`{"id":"tr-1","title":"Safe European Home","isDir":false,"album":"Give 'Em Enough Rope","albumId":"al-1","artist":"The Clash","artistId":"ar-1",`+
			`"track":1,"duration":103,"suffix":"mp3","contentType":"audio/mpeg"},`+
			`{"id":"tr-2","title":"English Civil War"}]}}}`)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	songs, err := c.AlbumSongs(t.Context(), testCreds, "al-1")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := "/rest/getAlbum"; got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
	if id := got.Query().Get("id"); id != "al-1" {
		t.Errorf("id = %q, want %q", id, "al-1")
	}
	want := []Song{
		{
			ID: "tr-1", Title: "Safe European Home", Artist: "The Clash", Album: "Give 'Em Enough Rope", ArtistID: "ar-1", AlbumID: "al-1",
			Track: 1, Duration: 103, ContentType: "audio/mpeg",
		},
		{ID: "tr-2", Title: "English Civil War"},
	}
	if !slices.Equal(songs, want) {
		t.Errorf("songs = %+v, want %+v", songs, want)
	}
}

func TestAlbums(t *testing.T) {
	tests := []struct {
		name      string
		offset    int
		size      int
		wantCalls []string // size and offset of each call
		want      int      // albums returned, from offset on
	}{
		{"first page", 0, 100, []string{"100 from 0"}, 100},
		{"later page", 40, 25, []string{"25 from 40"}, 25},
		{"last page, not full", 200, 100, []string{"100 from 200"}, 50},
		{"offset past the end", 300, 100, []string{"100 from 300"}, 0},
		{"size zero", 0, 0, nil, 0},
		{"negative size", 0, -1, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fake := &subsonictest.AlbumList{Total: 250}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			got, err := c.Albums(t.Context(), testCreds, AlbumList{Type: "starred"}, tt.offset, tt.size)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			for _, query := range fake.Calls {
				if listType := query.Get("type"); listType != "starred" {
					t.Errorf("type = %q, want %q", listType, "starred")
				}
				calls = append(calls, query.Get("size")+" from "+query.Get("offset"))
			}
			if !slices.Equal(calls, tt.wantCalls) {
				t.Errorf("calls = %q, want %q", calls, tt.wantCalls)
			}
			want := make([]Album, tt.want)
			for i := range want {
				n := strconv.Itoa(tt.offset + i)
				want[i] = Album{ID: "al-" + n, Name: "Album " + n}
			}
			if !slices.Equal(got, want) {
				t.Errorf("got %d albums, want the %d from %d on in the order of the list", len(got), tt.want, tt.offset)
			}
		})
	}
}

func TestAlbumsYearRange(t *testing.T) {
	tests := []struct {
		name     string
		list     AlbumList
		wantFrom []string // values of fromYear in the call
		wantTo   []string // values of toYear in the call
	}{
		{"range", AlbumList{Type: "byYear", FromYear: 1990, ToYear: 1999}, []string{"1990"}, []string{"1999"}},
		{"year zero", AlbumList{Type: "byYear"}, []string{"0"}, []string{"0"}},
		{"other list type", AlbumList{Type: "newest", FromYear: 1990, ToYear: 1999}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fake := &subsonictest.AlbumList{Total: 3}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			_, err := c.Albums(t.Context(), testCreds, tt.list, 0, 100)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if len(fake.Calls) != 1 {
				t.Fatalf("%d calls, want 1", len(fake.Calls))
			}
			query := fake.Calls[0]
			if from, to := query["fromYear"], query["toYear"]; !slices.Equal(from, tt.wantFrom) || !slices.Equal(to, tt.wantTo) {
				t.Errorf("fromYear, toYear = %q, %q, want %q, %q", from, to, tt.wantFrom, tt.wantTo)
			}
		})
	}
}

func TestAlbumsLongPage(t *testing.T) {
	// Arrange: a server that sends more albums than it is asked for
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, subsonictest.AlbumListJSON(0, 5))
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	got, err := c.Albums(t.Context(), testCreds, AlbumList{Type: "newest"}, 0, 3)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := []Album{{ID: "al-0", Name: "Album 0"}, {ID: "al-1", Name: "Album 1"}, {ID: "al-2", Name: "Album 2"}}
	if !slices.Equal(got, want) {
		t.Errorf("albums = %v, want %v", got, want)
	}
}

func TestAlbumCount(t *testing.T) {
	tests := []struct {
		name     string
		albums   int // in the list on the server
		lo, hi   int
		want     int
		maxCalls int
	}{
		{"range of one number", 37, 37, 37, 37, 0},
		// 20 answers are enough: 2 to the power of 20 is more than a million.
		{"large range", 37_412, 100, 1_000_000, 37_412, 20},
		{"list longer than the range", 5000, 0, 1000, 1000, 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fake := &subsonictest.AlbumList{Total: tt.albums}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			got, err := c.AlbumCount(t.Context(), testCreds, AlbumList{Type: "newest"}, tt.lo, tt.hi)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("count = %d, want %d", got, tt.want)
			}
			if len(fake.Calls) > tt.maxCalls {
				t.Errorf("%d calls, want at most %d", len(fake.Calls), tt.maxCalls)
			}
			for _, query := range fake.Calls {
				if listType, size := query.Get("type"), query.Get("size"); listType != "newest" || size != "1" {
					t.Errorf("call for %s albums of the type %q, want 1 of the type %q", size, listType, "newest")
				}
			}
		})
	}
}

func TestAlbumCountEveryEnd(t *testing.T) {
	// Arrange
	const lo, hi = 0, 20
	fake := &subsonictest.AlbumList{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	for albums := lo; albums <= hi; albums++ {
		fake.Total, fake.Calls = albums, nil

		// Act
		got, err := c.AlbumCount(t.Context(), testCreds, AlbumList{Type: "newest"}, lo, hi)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if got != albums {
			t.Errorf("count = %d, want %d", got, albums)
		}
	}
}

func TestAlbumCountError(t *testing.T) {
	// Arrange: the second call fails
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 2 {
			io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":0,"message":"Generic error"}}}`)
			return
		}
		io.WriteString(w, subsonictest.AlbumListJSON(0, 1))
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)

	// Act
	got, err := c.AlbumCount(t.Context(), testCreds, AlbumList{Type: "newest"}, 0, 1000)

	// Assert: a count that is not complete is not returned
	if err == nil {
		t.Error("no error, want one")
	}
	if got != 0 {
		t.Errorf("count = %d, want 0", got)
	}
}
