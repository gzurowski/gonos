package smapi

import "encoding/xml"

// GetAppLinkResponse gives Sonos the login URL and the link code to exchange for a token.
//
// See: https://docs.sonos.com/docs/getapplink#response
type GetAppLinkResponse struct {
	XMLName        xml.Name `xml:"http://www.sonos.com/Services/1.1 getAppLinkResponse"`
	AppURLStringID string   `xml:"getAppLinkResult>authorizeAccount>appUrlStringId"`
	RegURL         string   `xml:"getAppLinkResult>authorizeAccount>deviceLink>regUrl"`
	LinkCode       string   `xml:"getAppLinkResult>authorizeAccount>deviceLink>linkCode"`
	ShowLinkCode   bool     `xml:"getAppLinkResult>authorizeAccount>deviceLink>showLinkCode"`
}

// GetDeviceAuthTokenResponse contains the token that Sonos stores for later requests.
// The Sonos schema requires the elements in this order.
//
// See: https://docs.sonos.com/docs/getdeviceauthtoken
type GetDeviceAuthTokenResponse struct {
	XMLName        xml.Name `xml:"http://www.sonos.com/Services/1.1 getDeviceAuthTokenResponse"`
	AuthToken      string   `xml:"getDeviceAuthTokenResult>authToken"`
	PrivateKey     string   `xml:"getDeviceAuthTokenResult>privateKey"`
	UserIDHashCode string   `xml:"getDeviceAuthTokenResult>userInfo>userIdHashCode"`
	Nickname       string   `xml:"getDeviceAuthTokenResult>userInfo>nickname"`
}
