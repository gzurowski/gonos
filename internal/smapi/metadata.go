package smapi

import "encoding/xml"

// GetMetadataResponse contains one page of a collection.
//
// See: https://docs.sonos.com/docs/getmetadata
type GetMetadataResponse struct {
	XMLName xml.Name  `xml:"http://www.sonos.com/Services/1.1 getMetadataResponse"`
	Result  MediaList `xml:"getMetadataResult"`
}

// GetMediaMetadataResponse describes the track that the player requested.
//
// See: https://docs.sonos.com/docs/getmediametadata
type GetMediaMetadataResponse struct {
	XMLName xml.Name      `xml:"http://www.sonos.com/Services/1.1 getMediaMetadataResponse"`
	Result  MediaMetadata `xml:"getMediaMetadataResult"`
}

// GetExtendedMetadataResponse supplies details about one item to the Sonos app.
//
// See: https://docs.sonos.com/docs/getextendedmetadata
type GetExtendedMetadataResponse struct {
	XMLName xml.Name         `xml:"http://www.sonos.com/Services/1.1 getExtendedMetadataResponse"`
	Result  ExtendedMetadata `xml:"getExtendedMetadataResult"`
}

// ExtendedMetadata describes a collection or a track. Sonos expects exactly one of the two fields.
type ExtendedMetadata struct {
	Collection *MediaCollection `xml:"mediaCollection"`
	Metadata   *MediaMetadata   `xml:"mediaMetadata"`
}
