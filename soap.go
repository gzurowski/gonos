package main

import (
	"encoding/xml"
	"fmt"
	"io"
)

// envelope is a SOAP 1.1 request as sent by Sonos.
type envelope struct {
	XMLName xml.Name `xml:"http://schemas.xmlsoap.org/soap/envelope/ Envelope"`
	Body    struct {
		Requests []request `xml:",any"`
	} `xml:"Body"`
}

// request is the element in the SOAP body. Its name is the operation, such as getMetadata.
type request struct {
	XMLName xml.Name
}

// readRequest decodes a SOAP envelope and returns the single request in its body.
func readRequest(r io.Reader) (request, error) {
	var env envelope
	if err := xml.NewDecoder(r).Decode(&env); err != nil {
		return request{}, fmt.Errorf("decode SOAP envelope: %w", err)
	}
	if n := len(env.Body.Requests); n != 1 {
		return request{}, fmt.Errorf("SOAP body has %d requests, want 1", n)
	}
	return env.Body.Requests[0], nil
}
