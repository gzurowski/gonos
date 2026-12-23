package main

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

// rateItem sets the rating of the track with the given ID, as the user in creds.
// The Sonos app sends it when the user taps the heart button.
//
// See: https://docs.sonos.com/docs/rateitem
func (s *server) rateItem(ctx context.Context, creds subsonic.Credentials, id string, rating int) (smapi.RateItemResponse, error) {
	songID, ok := strings.CutPrefix(id, "track:")
	if !ok || songID == "" {
		return smapi.RateItemResponse{}, smapi.ErrItemNotFound
	}
	if err := s.setRating(ctx, creds, songID, rating); err != nil {
		return smapi.RateItemResponse{}, subsonicFault(err)
	}
	return smapi.RateItemResponse{}, nil
}

// setRating gives the song a star or removes its star.
func (s *server) setRating(ctx context.Context, creds subsonic.Credentials, songID string, rating int) error {
	switch rating {
	case ratingStarred:
		return s.subsonic.Star(ctx, creds, songID)
	case ratingNotStarred:
		return s.subsonic.Unstar(ctx, creds, songID)
	}
	return fmt.Errorf("unsupported rating %d", rating)
}
