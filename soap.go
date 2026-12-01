package main

import (
	"bytes"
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

// fault is a SOAP fault. It is also an error, so an operation can return one.
type fault struct {
	XMLName xml.Name `xml:"soap:Fault"`
	Code    string   `xml:"faultcode"`
	String  string   `xml:"faultstring"`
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

// handleSOAP answers POST /ws/sonos, the endpoint for every SMAPI call.
// It logs the operation, but not the body which contains the token.
func (s *server) handleSOAP(w http.ResponseWriter, r *http.Request) {
	req, err := readRequest(r.Body)
	if err != nil {
		slog.Warn("bad SOAP request", "err", err)
		writeSOAP(w, http.StatusInternalServerError, errUnknown)
		return
	}
	resp, err := s.dispatch(req)
	if err != nil {
		slog.Warn("SOAP operation failed", "op", req.XMLName.Local, "err", err)
		writeSOAP(w, http.StatusInternalServerError, errUnknown)
		return
	}
	writeSOAP(w, http.StatusOK, resp)
}

// dispatch runs the operation that req names and returns its response.
func (s *server) dispatch(req request) (any, error) {
	switch req.XMLName.Local {
	case "getAppLink":
		return s.getAppLink(), nil
	case "getLastUpdate":
		return s.getLastUpdate(time.Now()), nil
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
