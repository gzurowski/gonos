package catalog

import (
	"context"
	"maps"
	"slices"
	"strconv"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// Gonos lists and opens only the years in this range.
// The year 0 is left out: Gonic keeps an album without a year tag under it.
const (
	minYear = 1
	maxYear = 9999
)

// albumScanPageSize is the largest page of an album list that Subsonic sends.
//
// See: https://opensubsonic.github.io/docs/endpoints/getalbumlist2/
const albumScanPageSize = 500

func validYear(year int) bool {
	return year >= minYear && year <= maxYear
}

func (c *Catalog) yearList(ctx context.Context, p pageRequest) (smapi.MediaList, error) {
	years, err := c.albumYears(ctx)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return collectionPage(years, p, yearItem), nil
}

func yearItem(year int) smapi.MediaCollection {
	title := strconv.Itoa(year)
	return smapi.MediaCollection{ID: yearPrefix + title, ItemType: smapi.ItemAlbumList, Title: title}
}

// albumYears returns the years that have albums, newest first.
// Subsonic has no list of years, so albumYears reads every album.
func (c *Catalog) albumYears(ctx context.Context) ([]int, error) {
	list := subsonic.AlbumList{Type: "alphabeticalByName"}
	seen := map[int]bool{}
	for offset := 0; offset < maxAlbumListSize; offset += albumScanPageSize {
		albums, err := c.client.Albums(ctx, c.creds, list, offset, albumScanPageSize)
		if err != nil {
			return nil, err
		}
		for _, a := range albums {
			if !validYear(a.Year) {
				continue
			}
			seen[a.Year] = true
		}
		// A page that is not full ends the list.
		if len(albums) < albumScanPageSize {
			break
		}
	}
	years := slices.Sorted(maps.Keys(seen))
	slices.Reverse(years)
	return years, nil
}

func (c *Catalog) yearAlbumList(ctx context.Context, value string, p pageRequest) (smapi.MediaList, error) {
	year, err := strconv.Atoi(value)
	if err != nil || !validYear(year) {
		return smapi.MediaList{}, smapi.ErrItemNotFound
	}
	return c.albumListPage(ctx, subsonic.AlbumList{Type: "byYear", FromYear: year, ToYear: year}, p)
}
