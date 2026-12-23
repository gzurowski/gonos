package smapi

import "encoding/xml"

// GetMediaURIResponse gives the player the stream URL and the headers to send with each request.
//
// See: https://docs.sonos.com/docs/getmediauri
type GetMediaURIResponse struct {
	XMLName     xml.Name     `xml:"http://www.sonos.com/Services/1.1 getMediaURIResponse"`
	URI         string       `xml:"getMediaURIResult"`
	HTTPHeaders []HTTPHeader `xml:"httpHeaders>httpHeader"`
}

// HTTPHeader specifies a header for a stream request.
type HTTPHeader struct {
	Name  string `xml:"header"`
	Value string `xml:"value"`
}

// RateItemResponse tells the player whether to skip the track after a rating change.
//
// See: https://docs.sonos.com/docs/rateitem
type RateItemResponse struct {
	XMLName    xml.Name `xml:"http://www.sonos.com/Services/1.1 rateItemResponse"`
	ShouldSkip bool     `xml:"rateItemResult>shouldSkip"`
}
