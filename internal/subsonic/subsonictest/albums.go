// Package subsonictest provides a test handler for Subsonic album lists.
package subsonictest

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// AlbumList serves albums with IDs "al-0", "al-1" and so on.
// It records the query of each call.
type AlbumList struct {
	Total int
	Calls []url.Values
}

func (f *AlbumList) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/rest/getAlbumList2" {
		http.NotFound(w, r)
		return
	}
	// More calls than any test needs: a client that does not stop fails quickly.
	if len(f.Calls) == 100 {
		http.Error(w, "too many calls", http.StatusTooManyRequests)
		return
	}
	query := r.URL.Query()
	f.Calls = append(f.Calls, query)
	size, _ := strconv.Atoi(query.Get("size"))
	offset, _ := strconv.Atoi(query.Get("offset"))
	first := min(offset, f.Total)
	io.WriteString(w, AlbumListJSON(first, min(first+size, f.Total)))
}

// AlbumListJSON returns a response of getAlbumList2 with the albums from first to last-1.
func AlbumListJSON(first, last int) string {
	var b strings.Builder
	b.WriteString(`{"subsonic-response":{"status":"ok","version":"1.16.1","albumList2":{"album":[`)
	for i := first; i < last; i++ {
		if i > first {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":"al-%d","name":"Album %d","songCount":9}`, i, i)
	}
	b.WriteString(`]}}}`)
	return b.String()
}
