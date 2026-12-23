package subsonic

import "fmt"

// Error describes a failure that the Subsonic server reports.
//
// See: https://opensubsonic.github.io/docs/responses/error/
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("error %d: %s", e.Code, e.Message)
}

// Subsonic error codes.
//
// See: https://opensubsonic.github.io/docs/responses/error/
const (
	// CodeWrongCredentials indicates a wrong username or password.
	CodeWrongCredentials = 40
	// CodeNotFound indicates that the requested data does not exist.
	CodeNotFound = 70
)
