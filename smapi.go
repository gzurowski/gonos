package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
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

// getAppLinkResponse represents the response from the getAppLink API.
// It contains the URL of the login page and the link code
// with which Sonos then asks for the token.
//
// See: https://docs.sonos.com/docs/getapplink#response
type getAppLinkResponse struct {
	XMLName        xml.Name `xml:"http://www.sonos.com/Services/1.1 getAppLinkResponse"`
	AppURLStringID string   `xml:"getAppLinkResult>authorizeAccount>appUrlStringId"`
	RegURL         string   `xml:"getAppLinkResult>authorizeAccount>deviceLink>regUrl"`
	LinkCode       string   `xml:"getAppLinkResult>authorizeAccount>deviceLink>linkCode"`
	ShowLinkCode   bool     `xml:"getAppLinkResult>authorizeAccount>deviceLink>showLinkCode"` // false: the code is already in the URL
}

// getAppLink creates a link code and returns it with the URL of the login page.
// The URL starts with the configured public URL, never with a value from the request.
//
// See: https://docs.sonos.com/docs/getapplink
func (s *server) getAppLink() getAppLinkResponse {
	code := s.linkCodes.create()
	regURL := s.url.JoinPath("login")
	regURL.RawQuery = url.Values{"linkCode": {code}}.Encode()
	return getAppLinkResponse{
		AppURLStringID: "AppLinkMessage", // required by the schema
		RegURL:         regURL.String(),
		LinkCode:       code,
	}
}

// getDeviceAuthTokenResponse represents the response from the getDeviceAuthToken API.
// It contains the token that Sonos keeps and sends with every later request.
// The Sonos schema fixes the order of the elements, which is the order of the fields.
//
// See: https://docs.sonos.com/docs/getdeviceauthtoken
type getDeviceAuthTokenResponse struct {
	XMLName        xml.Name `xml:"http://www.sonos.com/Services/1.1 getDeviceAuthTokenResponse"`
	AuthToken      string   `xml:"getDeviceAuthTokenResult>authToken"`
	PrivateKey     string   `xml:"getDeviceAuthTokenResult>privateKey"`
	UserIDHashCode string   `xml:"getDeviceAuthTokenResult>userInfo>userIdHashCode"`
	Nickname       string   `xml:"getDeviceAuthTokenResult>userInfo>nickname"`
}

// getDeviceAuthToken returns the token of the login made with the link code.
// It hands the token out once. Without a login it returns smapi.ErrNotLinked.
//
// See: https://docs.sonos.com/docs/getdeviceauthtoken
func (s *server) getDeviceAuthToken(code string) (getDeviceAuthTokenResponse, error) {
	token, ok := s.linkCodes.take(code)
	if !ok {
		return getDeviceAuthTokenResponse{}, smapi.ErrNotLinked
	}
	creds, err := s.tokens.open(token)
	if err != nil {
		return getDeviceAuthTokenResponse{}, fmt.Errorf("open token: %w", err)
	}
	// Sonos gets a hash as the user ID, and the username itself only as the nickname.
	userID := sha256.Sum256([]byte(creds.User))
	return getDeviceAuthTokenResponse{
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

// getLastUpdateResponse represents the response from the getLastUpdate API.
// It contains the last update times for the catalog and favorites,
// as well as the poll interval and auto-refresh status.
//
// See: https://docs.sonos.com/docs/synchronize-your-service
type getLastUpdateResponse struct {
	XMLName            xml.Name `xml:"http://www.sonos.com/Services/1.1 getLastUpdateResponse"`
	Catalog            int64    `xml:"getLastUpdateResult>catalog"`
	Favorites          int64    `xml:"getLastUpdateResult>favorites"`
	PollInterval       int      `xml:"getLastUpdateResult>pollInterval"` // seconds
	AutoRefreshEnabled bool     `xml:"getLastUpdateResult>autoRefreshEnabled"`
}

// getLastUpdate returns the last update times for the catalog and favorites.
// now is the current time used to determine the last update for favorites.
//
// See: https://docs.sonos.com/docs/getlastupdate
func (s *server) getLastUpdate(now time.Time) getLastUpdateResponse {
	return getLastUpdateResponse{
		Catalog:            s.started.Unix(),
		Favorites:          now.Unix(),
		PollInterval:       60,
		AutoRefreshEnabled: true,
	}
}

// getMediaURIResponse represents the response from the getMediaURI API.
// It contains the URL of the audio stream and the headers that the player sends with each request.
//
// See: https://docs.sonos.com/docs/getmediauri
type getMediaURIResponse struct {
	XMLName     xml.Name     `xml:"http://www.sonos.com/Services/1.1 getMediaURIResponse"`
	URI         string       `xml:"getMediaURIResult"`
	HTTPHeaders []httpHeader `xml:"httpHeaders>httpHeader"`
}

// httpHeader is an HTTP header that the player sends with each request for the stream.
type httpHeader struct {
	Name  string `xml:"header"`
	Value string `xml:"value"`
}

// getMediaURI returns the URL of the audio stream of the track with the given ID.
// The URL holds no secret: the player gets the token of this request as a header
// and sends it with each request for the stream.
// The URL starts with the configured public URL, never with a value from the request.
//
// See: https://docs.sonos.com/docs/getmediauri
func (s *server) getMediaURI(token, id string) (getMediaURIResponse, error) {
	trackID, ok := strings.CutPrefix(id, "track:")
	if !ok || trackID == "" || trackID == "." || trackID == ".." {
		// Disallow relative paths like "." and ".."
		return getMediaURIResponse{}, smapi.ErrItemNotFound
	}
	// The ID is escaped, so that it stays one element of the path.
	streamURL := s.url.JoinPath("stream", url.PathEscape(trackID))
	return getMediaURIResponse{
		URI:         streamURL.String(),
		HTTPHeaders: []httpHeader{{Name: "authorization", Value: token}},
	}, nil
}

// rateItemResponse represents the response from the rateItem API.
//
// See: https://docs.sonos.com/docs/rateitem
type rateItemResponse struct {
	XMLName xml.Name `xml:"http://www.sonos.com/Services/1.1 rateItemResponse"`
	// ShouldSkip tells the player to skip the track. gonos never sets it.
	ShouldSkip bool `xml:"rateItemResult>shouldSkip"`
}

// rateItem sets the rating of the track with the given ID, as the user in creds.
// The Sonos app sends it when the user taps the heart button.
//
// See: https://docs.sonos.com/docs/rateitem
func (s *server) rateItem(ctx context.Context, creds subsonic.Credentials, id string, rating int) (rateItemResponse, error) {
	songID, ok := strings.CutPrefix(id, "track:")
	if !ok || songID == "" {
		return rateItemResponse{}, smapi.ErrItemNotFound
	}
	if err := s.setRating(ctx, creds, songID, rating); err != nil {
		return rateItemResponse{}, subsonicFault(err)
	}
	return rateItemResponse{}, nil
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
