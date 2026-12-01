package main

import (
	"encoding/xml"
	"net/url"
	"time"
)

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
