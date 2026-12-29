package catalog

import (
	"net/http/httptest"
	"testing"

	"github.com/gzurowski/gonos/internal/subsonic/subsonictest"
)

func TestGetMetadataYearAlbums(t *testing.T) {
	tests := []struct {
		name     string
		id       string
		wantYear string // in the calls to Subsonic
	}{
		{"year", "year:1994", "1994"},
		{"first year of the range", "year:1", "1"},
		{"last year of the range", "year:9999", "9999"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fake := &subsonictest.AlbumList{Total: 3}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newTestCatalog(t, srv.URL)

			// Act: the second album only, so a search for the total follows the page
			resp, err := c.GetMetadata(t.Context(), tt.id, 1, 1)

			// Assert: the call for the page and the calls for the total name the year
			if err != nil {
				t.Fatal(err)
			}
			if got := resp.Result; got.Count != 1 || got.Total != 3 {
				t.Errorf("count, total = %d, %d, want 1, 3", got.Count, got.Total)
			}
			for _, query := range fake.Calls {
				if listType, from, to := query.Get("type"), query.Get("fromYear"), query.Get("toYear"); listType != "byYear" || from != tt.wantYear || to != tt.wantYear {
					t.Errorf("call for the type %q and the years %q to %q, want %q and %q to %q", listType, from, to, "byYear", tt.wantYear, tt.wantYear)
				}
			}
		})
	}
}
