package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"time"

	"github.com/gzurowski/gonos/internal/catalog"
	"github.com/gzurowski/gonos/internal/smapi"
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
	trackID, ok := catalog.ParseTrackID(id)
	// JoinPath treats dot segments as relative paths.
	if !ok || trackID == "." || trackID == ".." {
		return smapi.GetMediaURIResponse{}, smapi.ErrItemNotFound
	}
	// The ID is escaped, so that it stays one element of the path.
	streamURL := s.url.JoinPath("stream", url.PathEscape(trackID))
	return smapi.GetMediaURIResponse{
		URI:         streamURL.String(),
		HTTPHeaders: []smapi.HTTPHeader{{Name: "authorization", Value: token}},
	}, nil
}
