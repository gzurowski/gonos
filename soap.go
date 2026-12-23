package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// handleSOAP answers POST /ws/sonos, the endpoint for every SMAPI call.
// It logs the operation, but not the body which contains the token.
func (s *server) handleSOAP(w http.ResponseWriter, r *http.Request) {
	req, headerToken, err := smapi.ReadRequest(r.Body)
	if err != nil {
		slog.Warn("bad SOAP request", "err", err)
		writeSOAP(w, http.StatusInternalServerError, smapi.ErrUnknown)
		return
	}
	token, from := soapToken(headerToken, r)
	addToRequestLine(r, slog.String("op", clip(req.XMLName.Local)), slog.String("token_from", from))
	resp, err := s.dispatch(r.Context(), req, token)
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

// soapToken returns the token of a SOAP request and where it was found.
// Sonos puts the token in the SOAP header. The Authorization header is the fallback.
func soapToken(headerToken string, r *http.Request) (token, from string) {
	if headerToken != "" {
		return headerToken, "soap_header"
	}
	if t := bearerToken(r); t != "" {
		return t, "authorization"
	}
	return "", "none"
}

// dispatch runs the operation that req names and returns its response.
// An error that is a fault is sent to Sonos. Any other error is only logged.
func (s *server) dispatch(ctx context.Context, req smapi.Request, token string) (any, error) {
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
	creds, err := s.authorize(token)
	if err != nil {
		return nil, err
	}
	switch req.XMLName.Local {
	case "getExtendedMetadata":
		return s.getExtendedMetadata(ctx, creds, req.ID)
	case "getMediaMetadata":
		return s.getMediaMetadata(ctx, creds, req.ID)
	case "getMediaURI":
		return s.getMediaURI(token, req.ID)
	case "getMetadata":
		if req.Recursive {
			return s.getMetadataRecursive(ctx, creds, req.ID, req.Index, req.Count)
		}
		return s.getMetadata(ctx, creds, req.ID, req.Index, req.Count)
	case "rateItem":
		return s.rateItem(ctx, creds, req.ID, req.Rating)
	case "search":
		return s.search(ctx, creds, req.ID, req.Term, req.Index, req.Count)
	}
	return nil, errors.New("unsupported operation")
}

// subsonicFault maps Subsonic errors to corresponding Sonos faults.
//
// See: https://opensubsonic.github.io/docs/responses/error/
// See: https://docs.sonos.com/docs/error-handling
func subsonicFault(err error) error {
	e, ok := errors.AsType[*subsonic.Error](err)
	if !ok {
		return err
	}
	switch e.Code {
	case subsonic.CodeWrongCredentials:
		return smapi.ErrLoginUnauthorized
	case subsonic.CodeNotFound:
		return smapi.ErrItemNotFound
	}
	return err
}

// writeSOAP sends v, a response or a fault, in a SOAP envelope.
// If v cannot be encoded, it sends a plain error in its place.
func writeSOAP(w http.ResponseWriter, status int, v any) {
	if err := smapi.Write(w, status, v); err != nil {
		slog.Error("encode SOAP response", "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
}
