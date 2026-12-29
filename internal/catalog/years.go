package catalog

import (
	"context"
	"strconv"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// Gonos opens only the years in this range.
// The year 0 is left out: Gonic keeps an album without a year tag under it.
const (
	minYear = 1
	maxYear = 9999
)

func (c *Catalog) yearAlbumList(ctx context.Context, value string, p pageRequest) (smapi.MediaList, error) {
	year, err := strconv.Atoi(value)
	if err != nil || year < minYear || year > maxYear {
		return smapi.MediaList{}, smapi.ErrItemNotFound
	}
	return c.albumListPage(ctx, subsonic.AlbumList{Type: "byYear", FromYear: year, ToYear: year}, p)
}
