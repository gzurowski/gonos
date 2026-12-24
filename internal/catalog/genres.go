package catalog

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

func (c *Catalog) genreList(ctx context.Context, p pageRequest) (smapi.MediaList, error) {
	genres, err := c.client.Genres(ctx, c.creds)
	if err != nil {
		return smapi.MediaList{}, err
	}
	genres = slices.DeleteFunc(genres, func(g subsonic.Genre) bool {
		return g.Name == "" || g.AlbumCount <= 0 || len(g.Name) > maxIDLength-len(genrePrefix)
	})
	slices.SortStableFunc(genres, func(a, b subsonic.Genre) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return collectionPage(genres, p, genreItem), nil
}

func genreItem(g subsonic.Genre) smapi.MediaCollection {
	return smapi.MediaCollection{ID: genrePrefix + g.Name, ItemType: smapi.ItemAlbumList, Title: g.Name}
}

func (c *Catalog) genreAlbumList(ctx context.Context, genre string, p pageRequest) (smapi.MediaList, error) {
	return c.albumListPage(ctx, subsonic.AlbumList{Type: "byGenre", Genre: genre}, p)
}
