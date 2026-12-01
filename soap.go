package main

import (
	"cmp"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gzurowski/gonos/internal/smapi"
)

// handleSOAP answers POST /ws/sonos, the endpoint for every SMAPI call.
// It logs the operation, but not the body which contains the token.
func (s *server) handleSOAP(w http.ResponseWriter, r *http.Request) {
	req, token, err := smapi.ReadRequest(r.Body)
	if err != nil {
		slog.Warn("bad SOAP request", "err", err)
		writeSOAP(w, http.StatusInternalServerError, smapi.ErrUnknown)
		return
	}
	// Sonos puts the token in the SOAP header. The Authorization header is the fallback.
	resp, err := s.dispatch(req, cmp.Or(token, bearerToken(r)))
	if f, ok := errors.AsType[*smapi.Fault](err); ok {
		// The operation chose this fault as its answer, so it is sent as it is.
		slog.Debug("SOAP fault", "op", req.XMLName.Local, "code", f.Code)
		writeSOAP(w, http.StatusInternalServerError, f)
		return
	}
	if err != nil {
		slog.Warn("SOAP operation failed", "op", req.XMLName.Local, "err", err)
		writeSOAP(w, http.StatusInternalServerError, smapi.ErrUnknown)
		return
	}
	writeSOAP(w, http.StatusOK, resp)
}

// dispatch runs the operation that req names and returns its response.
// An error that is a fault is sent to Sonos. Any other error is only logged.
func (s *server) dispatch(req smapi.Request, token string) (any, error) {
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
// If v cannot be encoded, it sends a plain error in its place.
func writeSOAP(w http.ResponseWriter, status int, v any) {
	if err := smapi.Write(w, status, v); err != nil {
		slog.Error("encode SOAP response", "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
}
