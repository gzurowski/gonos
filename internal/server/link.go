package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"

	"github.com/gzurowski/gonos/internal/smapi"
)

// privateKey is sent to Sonos with every token. It is not a secret: a service needs
// a real key only to refresh tokens, and gonos refreshes none.
// Keep this value from the Sonos docs.
//
// See: https://docs.sonos.com/docs/add-browser-authentication#success-response-to-getdeviceauthtoken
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
