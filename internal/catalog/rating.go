package catalog

import (
	"context"
	"fmt"
	"strings"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// ratingProperty is the name of the property with the rating of a track.
// The Sonos app shows the rating as a heart button.
// The Content Action in the Sonos developer portal must have the same name.
//
// See: https://docs.sonos.com/sonos-demo/docs/develop-ratings
const ratingProperty = "rating"

// The ratings of a track. The Content Action must have the same numbers.
const (
	ratingNotStarred = 100
	ratingStarred    = 101
)

// rating returns the rating of a song.
func rating(sg subsonic.Song) int {
	if sg.Starred != "" {
		return ratingStarred
	}
	return ratingNotStarred
}

// RateItem sets the rating of the track with the given ID.
// The Sonos app sends it when the user taps the heart button.
//
// See: https://docs.sonos.com/docs/rateitem
func (c *Catalog) RateItem(ctx context.Context, id string, rating int) (smapi.RateItemResponse, error) {
	songID, ok := strings.CutPrefix(id, "track:")
	if !ok || songID == "" {
		return smapi.RateItemResponse{}, smapi.ErrItemNotFound
	}
	return smapi.RateItemResponse{}, c.setRating(ctx, songID, rating)
}

// setRating gives the song a star or removes its star.
func (c *Catalog) setRating(ctx context.Context, songID string, rating int) error {
	switch rating {
	case ratingStarred:
		return c.client.Star(ctx, c.creds, songID)
	case ratingNotStarred:
		return c.client.Unstar(ctx, c.creds, songID)
	}
	return fmt.Errorf("unsupported rating %d", rating)
}
