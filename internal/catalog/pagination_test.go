package catalog

import (
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

func TestMenuPage(t *testing.T) {
	items := []smapi.MediaCollection{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}}
	tests := []struct {
		name      string
		index     int
		count     int
		wantIndex int
		wantIDs   []string
	}{
		{"first page", 0, 2, 0, []string{"a", "b"}},
		{"second page", 2, 2, 2, []string{"c", "d"}},
		{"last page, not full", 4, 2, 4, []string{"e"}},
		{"whole list", 0, 5, 0, []string{"a", "b", "c", "d", "e"}},
		{"count larger than the list", 0, 100, 0, []string{"a", "b", "c", "d", "e"}},
		{"largest count", 1, math.MaxInt, 1, []string{"b", "c", "d", "e"}},
		{"index at the end", 5, 2, 5, nil},
		// The response repeats the index of the request, as the Sonos docs ask.
		{"index past the end", 9, 2, 9, nil},
		{"largest index and count", math.MaxInt, math.MaxInt, math.MaxInt, nil},
		{"negative index", -1, 2, 0, []string{"a", "b"}},
		{"count zero", 0, 0, 0, nil},
		{"negative count", 0, -1, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := newPageRequest(tt.index, tt.count).menu(items)

			// Assert
			var ids []string
			for _, item := range got.Collections {
				ids = append(ids, item.ID)
			}
			if !slices.Equal(ids, tt.wantIDs) {
				t.Errorf("items = %q, want %q", ids, tt.wantIDs)
			}
			if got.Index != tt.wantIndex {
				t.Errorf("index = %d, want %d", got.Index, tt.wantIndex)
			}
			if got.Count != len(tt.wantIDs) {
				t.Errorf("count = %d, want %d", got.Count, len(tt.wantIDs))
			}
			if got.Total != len(items) {
				t.Errorf("total = %d, want %d", got.Total, len(items))
			}
		})
	}
}

func TestMenuPageKeepsOriginalIDs(t *testing.T) {
	// Arrange
	items := []smapi.MediaCollection{{ID: "albums:newest"}}
	page := newPageRequest(0, 1).menu(items)

	// Act
	page.Collections[0].ID = "albums:other"

	// Assert
	if got := items[0].ID; got != "albums:newest" {
		t.Errorf("menu ID = %q, want %q", got, "albums:newest")
	}
}

func TestPageTracksBeforeContainers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id != "parent" {
			io.WriteString(w, `{"subsonic-response":{"status":"ok","directory":{"id":"`+id+`"}}}`)
			return
		}
		io.WriteString(w, `{"subsonic-response":{"status":"ok","directory":{"id":"parent","child":[`+
			`{"id":"a","coverArt":"a","isDir":true},{"id":"b","coverArt":"b","isDir":true},{"id":"c","coverArt":"c","isDir":true},`+
			`{"id":"x","coverArt":"x"},{"id":"y","coverArt":"y"},{"id":"z","coverArt":"z"}]}}}`)
	}))
	defer srv.Close()
	tests := []struct {
		name    string
		index   int
		count   int
		wantIDs []string
	}{
		{"tracks only", 0, 2, []string{"x", "y"}},
		{"last track and first containers", 2, 3, []string{"z", "a", "b"}},
		{"containers only", 4, 5, []string{"b", "c"}},
		{"whole list", 0, 100, []string{"x", "y", "z", "a", "b", "c"}},
		{"index at the end", 6, 2, nil},
		{"largest index and count", math.MaxInt, math.MaxInt, nil},
		{"zero count", 1, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestCatalog(t, srv.URL)
			var covers []string
			c.artURI = func(creds subsonic.Credentials, id string) string {
				covers = append(covers, id)
				return testArtURI(creds, id)
			}

			// Act
			resp, err := c.GetMetadata(t.Context(), "directory:parent", tt.index, tt.count)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			got := resp.Result
			var ids []string
			for _, item := range got.Metadata {
				ids = append(ids, strings.TrimPrefix(item.ID, "track:"))
			}
			for _, item := range got.Collections {
				ids = append(ids, strings.TrimPrefix(item.ID, "directory:"))
			}
			if !slices.Equal(ids, tt.wantIDs) {
				t.Errorf("items = %q, want %q", ids, tt.wantIDs)
			}
			if !slices.Equal(covers, tt.wantIDs) {
				t.Errorf("covers = %q, want %q", covers, tt.wantIDs)
			}
			if got.Index != tt.index || got.Count != len(tt.wantIDs) || got.Total != 6 {
				t.Errorf("index, count, total = %d, %d, %d, want %d, %d, 6", got.Index, got.Count, got.Total, tt.index, len(tt.wantIDs))
			}
		})
	}
}

func TestPageMaxSize(t *testing.T) {
	// Arrange: a list longer than the largest page
	items := make([]smapi.MediaCollection, maxPageSize+1)

	// Act
	got := newPageRequest(0, len(items)).menu(items)

	// Assert
	if got.Count != maxPageSize || len(got.Collections) != maxPageSize {
		t.Errorf("count = %d with %d items, want %d", got.Count, len(got.Collections), maxPageSize)
	}
	if got.Total != len(items) {
		t.Errorf("total = %d, want %d", got.Total, len(items))
	}
}

func TestPageEmptyList(t *testing.T) {
	// Act
	got := newPageRequest(0, 100).menu(nil)

	// Assert
	if got.Count != 0 || got.Total != 0 || len(got.Collections) != 0 || len(got.Metadata) != 0 {
		t.Errorf("page = %+v, want no items", got)
	}
}
