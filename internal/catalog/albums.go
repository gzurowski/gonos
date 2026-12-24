package catalog

import (
	"context"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// maxAlbumListSize is the largest number of albums that gonos shows of one album list.
// It limits the search for the end of a list to 20 calls.
const maxAlbumListSize = 1_000_000

const randomAlbumListType = "random"

func (c *Catalog) artistAlbumList(ctx context.Context, artistID string, p pageRequest) (smapi.MediaList, error) {
	albums, err := c.client.ArtistAlbums(ctx, c.creds, artistID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return collectionPage(albums, p, c.albumItem), nil
}

// Each call to Subsonic returns other albums, so the result of one call is the whole list.
func (c *Catalog) randomAlbumList(ctx context.Context, p pageRequest) (smapi.MediaList, error) {
	albums, err := c.client.Albums(ctx, c.creds, subsonic.AlbumList{Type: randomAlbumListType}, 0, maxPageSize)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return collectionPage(albums, p, c.albumItem), nil
}

// albumListPage returns one page of the given album list.
// Subsonic reports no total, so the page is followed by a search for the end of the list.
func (c *Catalog) albumListPage(ctx context.Context, list subsonic.AlbumList, p pageRequest) (smapi.MediaList, error) {
	ctx, cancel := context.WithTimeout(ctx, subsonic.RequestTimeout)
	defer cancel()

	// The response repeats the index of the request. Only the offset that Subsonic gets has a limit.
	// Within these limits, sums with the offset cannot overflow.
	offset := min(p.index, maxAlbumListSize)
	albums, err := c.client.Albums(ctx, c.creds, list, offset, min(p.count, maxAlbumListSize-offset))
	if err != nil {
		return smapi.MediaList{}, err
	}

	// The total is in the range lo to hi. A page with albums raises lo to its end.
	// A page that is not full ends the list, so it lowers hi to the same number.
	end := offset + len(albums)
	lo, hi := 0, maxAlbumListSize
	if len(albums) > 0 {
		lo = end
	}
	if len(albums) < p.count {
		hi = end
	}
	total, err := c.client.AlbumCount(ctx, c.creds, list, lo, hi)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return smapi.MediaList{Index: p.index, Count: len(albums), Total: total, Collections: mapItems(albums, c.albumItem)}, nil
}

func (c *Catalog) albumTrackList(ctx context.Context, albumID string, p pageRequest) (smapi.MediaList, error) {
	songs, err := c.client.AlbumSongs(ctx, c.creds, albumID)
	if err != nil {
		return smapi.MediaList{}, err
	}
	return c.trackPage(songs, p), nil
}
