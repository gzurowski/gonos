package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// privateKey is sent to Sonos with every token. gonos has no use for it.
// The value is the one that Bonob sends, which Sonos S2 is known to accept.
const privateKey = "alwaysReauthenticate"

// nicknameSize is the maximum length of a nickname in the Sonos schema, in characters.
const nicknameSize = 32

// getAppLink creates a link code and returns it with the URL of the login page.
// The URL starts with the configured public URL, never with a value from the request.
//
// See: https://docs.sonos.com/docs/getapplink
func (s *server) getAppLink() smapi.GetAppLinkResponse {
	code := s.linkCodes.create()
	regURL := s.url.JoinPath("login")
	regURL.RawQuery = url.Values{"linkCode": {code}}.Encode()
	return smapi.GetAppLinkResponse{
		AppURLStringID: "AppLinkMessage", // required by the schema
		RegURL:         regURL.String(),
		LinkCode:       code,
	}
}

// getDeviceAuthToken returns the token of the login made with the link code.
// It hands the token out once. Without a login it returns smapi.ErrNotLinked.
//
// See: https://docs.sonos.com/docs/getdeviceauthtoken
func (s *server) getDeviceAuthToken(code string) (smapi.GetDeviceAuthTokenResponse, error) {
	token, ok := s.linkCodes.take(code)
	if !ok {
		return smapi.GetDeviceAuthTokenResponse{}, smapi.ErrNotLinked
	}
	creds, err := s.tokens.open(token)
	if err != nil {
		return smapi.GetDeviceAuthTokenResponse{}, fmt.Errorf("open token: %w", err)
	}
	// Sonos gets a hash as the user ID, and the username itself only as the nickname.
	userID := sha256.Sum256([]byte(creds.User))
	return smapi.GetDeviceAuthTokenResponse{
		AuthToken:      token,
		PrivateKey:     privateKey,
		UserIDHashCode: hex.EncodeToString(userID[:]),
		Nickname:       nickname(creds.User),
	}, nil
}

// nickname returns the name that Sonos shows for the account:
// the username, cut to nicknameSize characters.
func nickname(user string) string {
	// Runes, not bytes, so that a character of several bytes is not cut in half.
	r := []rune(user)
	return string(r[:min(len(r), nicknameSize)])
}

// getLastUpdate returns the last update times for the catalog and favorites.
// now is the current time used to determine the last update for favorites.
//
// See: https://docs.sonos.com/docs/getlastupdate
func (s *server) getLastUpdate(now time.Time) smapi.GetLastUpdateResponse {
	return smapi.GetLastUpdateResponse{
		Catalog:            s.started.Unix(),
		Favorites:          now.Unix(),
		PollInterval:       60,
		AutoRefreshEnabled: true,
	}
}

// getMediaURI returns the URL of the audio stream of the track with the given ID.
// The URL holds no secret: the player gets the token of this request as a header
// and sends it with each request for the stream.
// The URL starts with the configured public URL, never with a value from the request.
//
// See: https://docs.sonos.com/docs/getmediauri
func (s *server) getMediaURI(token, id string) (smapi.GetMediaURIResponse, error) {
	trackID, ok := strings.CutPrefix(id, "track:")
	if !ok || trackID == "" || trackID == "." || trackID == ".." {
		// Disallow relative paths like "." and ".."
		return smapi.GetMediaURIResponse{}, smapi.ErrItemNotFound
	}
	// The ID is escaped, so that it stays one element of the path.
	streamURL := s.url.JoinPath("stream", url.PathEscape(trackID))
	return smapi.GetMediaURIResponse{
		URI:         streamURL.String(),
		HTTPHeaders: []smapi.HTTPHeader{{Name: "authorization", Value: token}},
	}, nil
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
