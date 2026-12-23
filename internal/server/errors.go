package server

import (
	"errors"
	"net/http"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

// Streams and covers use the HTTP status. SOAP calls use the fault.
// A nil fault leaves the original error available for logging.
//
// See: https://opensubsonic.github.io/docs/responses/error/
// See: https://docs.sonos.com/docs/error-handling
func mapSubsonicError(err error) (status int, fault *smapi.Fault) {
	e, ok := errors.AsType[*subsonic.Error](err)
	if !ok {
		return http.StatusBadGateway, nil
	}
	switch e.Code {
	case subsonic.CodeWrongCredentials:
		return http.StatusUnauthorized, smapi.ErrLoginUnauthorized
	case subsonic.CodeNotFound:
		return http.StatusNotFound, smapi.ErrItemNotFound
	}
	return http.StatusBadGateway, nil
}

func soapFault(err error) (*smapi.Fault, bool) {
	if _, fault := mapSubsonicError(err); fault != nil {
		return fault, true
	}
	return errors.AsType[*smapi.Fault](err)
}
