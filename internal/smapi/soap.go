package smapi

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

const (
	envelopeStart = xml.Header + `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body>`
	envelopeEnd   = `</soap:Body></soap:Envelope>`
)

// envelope is a SOAP 1.1 request as sent by Sonos.
// The header holds more than the token, but gonos reads nothing else from it.
//
// See: https://docs.sonos.com/docs/soap-requests-and-responses
type envelope struct {
	XMLName xml.Name `xml:"http://schemas.xmlsoap.org/soap/envelope/ Envelope"`
	Token   string   `xml:"Header>credentials>loginToken>token"`
	Body    struct {
		Requests []Request `xml:",any"`
	} `xml:"Body"`
}

// Request is the element in the SOAP body. Its name is the operation, such as getMetadata.
// The other fields are parameters, each of which only some operations have.
type Request struct {
	XMLName   xml.Name
	LinkCode  string `xml:"linkCode"`
	ID        string `xml:"id"`
	Term      string `xml:"term"`
	Index     int    `xml:"index"`
	Count     int    `xml:"count"`
	Recursive bool   `xml:"recursive"`
	Rating    int    `xml:"rating"`
}

// ReadRequest decodes a SOAP envelope. It returns the single request in the body
// and the token in the header, which is empty if the header has none.
func ReadRequest(r io.Reader) (Request, string, error) {
	// Read the entire body so the server's size limit also covers trailing whitespace.
	data, err := io.ReadAll(r)
	if err != nil {
		return Request{}, "", fmt.Errorf("read SOAP request: %w", err)
	}
	var env envelope
	dec := xml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&env); err != nil {
		return Request{}, "", fmt.Errorf("decode SOAP envelope: %w", withoutValue(err))
	}
	if len(bytes.Trim(data[dec.InputOffset():], " \t\r\n")) != 0 {
		return Request{}, "", errors.New("unexpected data after SOAP envelope")
	}
	if n := len(env.Body.Requests); n != 1 {
		return Request{}, "", fmt.Errorf("SOAP body has %d requests, want 1", n)
	}
	return env.Body.Requests[0], env.Token, nil
}

// withoutValue removes the value from the error for a number that does not parse.
// The value comes from the request body, and errors end up in the log.
func withoutValue(err error) error {
	numErr, ok := errors.AsType[*strconv.NumError](err)
	if !ok {
		return err
	}
	return fmt.Errorf("bad number: %w", numErr.Err)
}

// Write sends v, a response or a fault, in a SOAP envelope.
// If v cannot be encoded, it returns the error and sends nothing.
func Write(w http.ResponseWriter, status int, v any) error {
	var buf bytes.Buffer
	buf.WriteString(envelopeStart)
	if err := xml.NewEncoder(&buf).Encode(v); err != nil {
		return err
	}
	buf.WriteString(envelopeEnd)

	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(status)
	w.Write(buf.Bytes())
	return nil
}
