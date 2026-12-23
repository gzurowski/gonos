package subsonic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestGenres(t *testing.T) {
	tests := []struct {
		name   string
		genres string // the result in the response
		want   []Genre
	}{
		{
			"two genres",
			`{"genre":[{"songCount":28,"albumCount":3,"value":"Hip-Hop/Rap"},{"songCount":6,"albumCount":0,"value":"Rock & Roll"}]}`,
			[]Genre{{Name: "Hip-Hop/Rap", AlbumCount: 3}, {Name: "Rock & Roll"}},
		},
		{"empty library", `{}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","genres":`+tt.genres+`}}`)
			}))
			defer srv.Close()
			c := newTestClient(t, srv.URL)

			// Act
			got, err := c.Genres(t.Context(), testCreds)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if want := "/rest/getGenres"; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("genres = %v, want %v", got, tt.want)
			}
		})
	}
}
