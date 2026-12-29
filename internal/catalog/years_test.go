package catalog

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"github.com/gzurowski/gonos/internal/subsonic"
	"github.com/gzurowski/gonos/internal/subsonic/subsonictest"
)

// yearAlbums serves an album list with one album for each year, in the given order.
// The year 0 is an album without a year. It records the list type and the page of each call.
type yearAlbums struct {
	years []int
	calls []string
}

func (f *yearAlbums) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	f.calls = append(f.calls, query.Get("size")+" of "+query.Get("type")+" from "+query.Get("offset"))
	size, _ := strconv.Atoi(query.Get("size"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	first := min(offset, len(f.years))
	page := f.years[first:min(first+size, len(f.years))]
	albums := make([]subsonic.Album, len(page))
	for i, year := range page {
		albums[i] = subsonic.Album{ID: "al-" + strconv.Itoa(first+i), Year: year}
	}
	body, _ := json.Marshal(albums)
	io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":`+string(body)+`}}}`)
}

func TestGetMetadataYears(t *testing.T) {
	// Arrange
	fake := &yearAlbums{years: []int{1987, 2001, 1994}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)

	// Act: the second year only
	resp, err := c.GetMetadata(t.Context(), "years", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<getMetadataResponse xmlns="http://www.sonos.com/Services/1.1"><getMetadataResult>` +
		`<index>1</index><count>1</count><total>3</total>` +
		`<mediaCollection><id>year:1994</id><itemType>albumList</itemType><title>1994</title></mediaCollection>` +
		`</getMetadataResult></getMetadataResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMetadataYearItems(t *testing.T) {
	// Two full pages of Subsonic.
	twoPages := slices.Repeat([]int{1990}, 1000)
	tests := []struct {
		name      string
		years     []int    // of the albums, in the order of the server
		want      []string // IDs
		wantCalls int
	}{
		{"each year once, newest first", []int{1994, 2001, 1994, 1987}, []string{"year:2001", "year:1994", "year:1987"}, 1},
		{"album without a year", []int{0, 1994}, []string{"year:1994"}, 1},
		{"ends of the range", []int{-1, 1, 9999, 10000}, []string{"year:9999", "year:1"}, 1},
		{"no albums", nil, nil, 1},
		{"year on the third page", slices.Concat(twoPages, []int{2020}), []string{"year:2020", "year:1990"}, 3},
		// A full page does not show the end of the list: one more call finds it.
		{"year at the end of a full page", slices.Concat(twoPages[:999], []int{2020}), []string{"year:2020", "year:1990"}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fake := &yearAlbums{years: tt.years}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newTestCatalog(t, srv.URL)

			// Act
			resp, err := c.GetMetadata(t.Context(), "years", 0, 100)

			// Assert: the calls read every album, in pages of 500
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, item := range resp.Result.Collections {
				got = append(got, item.ID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("IDs = %q, want %q", got, tt.want)
			}
			if len(fake.calls) != tt.wantCalls {
				t.Errorf("%d calls, want %d", len(fake.calls), tt.wantCalls)
			}
			for i, call := range fake.calls {
				if want := "500 of alphabeticalByName from " + strconv.Itoa(500*i); call != want {
					t.Errorf("call %d = %q, want %q", i+1, call, want)
				}
			}
		})
	}
}

func TestGetMetadataYearsError(t *testing.T) {
	// Arrange: Subsonic rejects the call for the second page
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 2 {
			io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
			return
		}
		io.WriteString(w, subsonictest.AlbumListJSON(0, 500))
	}))
	defer srv.Close()
	c := newTestCatalog(t, srv.URL)

	// Act
	_, err := c.GetMetadata(t.Context(), "years", 0, 100)

	// Assert: no list from the first page alone
	assertSubsonicError(t, err, subsonic.CodeWrongCredentials)
}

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
