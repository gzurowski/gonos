package main

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"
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
		Requests []request `xml:",any"`
	} `xml:"Body"`
}

// request is the element in the SOAP body. Its name is the operation, such as getMetadata.
// The other fields are parameters, each of which only some operations have.
type request struct {
	XMLName  xml.Name
	LinkCode string `xml:"linkCode"`
	ID       string `xml:"id"`
	Index    int    `xml:"index"`
	Count    int    `xml:"count"`
}

// readRequest decodes a SOAP envelope. It returns the single request in the body
// and the token in the header, which is empty if the header has none.
func readRequest(r io.Reader) (request, string, error) {
	var env envelope
	if err := xml.NewDecoder(r).Decode(&env); err != nil {
		return request{}, "", fmt.Errorf("decode SOAP envelope: %w", withoutValue(err))
	}
	if n := len(env.Body.Requests); n != 1 {
		return request{}, "", fmt.Errorf("SOAP body has %d requests, want 1", n)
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

// fault is a SOAP fault. It is also an error, so an operation can return one.
type fault struct {
	XMLName xml.Name     `xml:"soap:Fault"`
	Code    string       `xml:"faultcode"`
	String  string       `xml:"faultstring"`
	Detail  *faultDetail `xml:"detail"` // left out when nil
}

// faultDetail is the Sonos-specific part of a fault. Only some faults have one.
// The fields are in the order of the Sonos schema. The samples in the docs show the reverse.
//
// See: https://docs.sonos.com/docs/error-handling
type faultDetail struct {
	SonosError    int    `xml:"http://www.sonos.com/Services/1.1 SonosError"`
	ExceptionInfo string `xml:"http://www.sonos.com/Services/1.1 ExceptionInfo"`
}

func (f *fault) Error() string {
	return f.Code + ": " + f.String
}

// errUnknown is a generic SOAP fault for unknown errors.
// The actual errors are logged but not exposed to the caller.
var errUnknown = &fault{
	Code:   "Server.ServiceUnknownError",
	String: "An unknown error occurred.",
}

// errNotLinked is the fault for a link code that has no login yet.
// It tells Sonos to ask again.
//
// See: https://docs.sonos.com/docs/getdeviceauthtoken
var errNotLinked = &fault{
	Code:   "Client.NOT_LINKED_RETRY",
	String: "No login with this link code yet.",
	Detail: &faultDetail{SonosError: 5, ExceptionInfo: "NOT_LINKED_RETRY"},
}

// errLoginUnsupported is the fault for a request without a token.
// The Sonos docs name no fault for this case. This is the one that Bonob sends.
var errLoginUnsupported = &fault{
	Code:   "Client.LoginUnsupported",
	String: "Missing credentials.",
}

// errLoginUnauthorized is the fault for a token that gonos does not accept.
//
// See: https://docs.sonos.com/docs/use-authentication-tokens
var errLoginUnauthorized = &fault{
	Code:   "Client.LoginUnauthorized",
	String: "Failed to authenticate. Reauthorize the account in the Sonos app.",
}

// errItemNotFound is the fault for an ID that names no item.
//
// See: https://docs.sonos.com/docs/error-handling
var errItemNotFound = &fault{
	Code:   "Client.ItemNotFound",
	String: "The requested item does not exist.",
}

// handleSOAP answers POST /ws/sonos, the endpoint for every SMAPI call.
// It logs the operation, but not the body which contains the token.
func (s *server) handleSOAP(w http.ResponseWriter, r *http.Request) {
	req, token, err := readRequest(r.Body)
	if err != nil {
		slog.Warn("bad SOAP request", "err", err)
		writeSOAP(w, http.StatusInternalServerError, errUnknown)
		return
	}
	// Sonos puts the token in the SOAP header. The Authorization header is the fallback.
	resp, err := s.dispatch(req, cmp.Or(token, bearerToken(r)))
	if f, ok := errors.AsType[*fault](err); ok {
		// The operation chose this fault as its answer, so it is sent as it is.
		slog.Debug("SOAP fault", "op", req.XMLName.Local, "code", f.Code)
		writeSOAP(w, http.StatusInternalServerError, f)
		return
	}
	if err != nil {
		slog.Warn("SOAP operation failed", "op", req.XMLName.Local, "err", err)
		writeSOAP(w, http.StatusInternalServerError, errUnknown)
		return
	}
	writeSOAP(w, http.StatusOK, resp)
}

// dispatch runs the operation that req names and returns its response.
// An error that is a fault is sent to Sonos. Any other error is only logged.
func (s *server) dispatch(req request, token string) (any, error) {
	// These operations run without a token. The first two link the account,
	// and getLastUpdate returns no user data.
	switch req.XMLName.Local {
	case "getAppLink":
		return s.getAppLink(), nil
	case "getDeviceAuthToken":
		return s.getDeviceAuthToken(req.LinkCode)
	case "getLastUpdate":
		return s.getLastUpdate(time.Now()), nil
	}
	// Every other operation needs a token, also one that gonos does not know.
	if _, err := s.authorize(token); err != nil {
		return nil, err
	}
	switch req.XMLName.Local {
	case "getMetadata":
		return getMetadata(req.ID, req.Index, req.Count)
	}
	return nil, errors.New("unsupported operation")
}

// writeSOAP sends v, a response or a fault, in a SOAP envelope.
func writeSOAP(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	buf.WriteString(envelopeStart)
	if err := xml.NewEncoder(&buf).Encode(v); err != nil {
		slog.Error("encode SOAP response", "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	buf.WriteString(envelopeEnd)

	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}
