package smapi

import "encoding/xml"

// Fault is a SOAP fault. It is also an error, so an operation can return one.
type Fault struct {
	XMLName xml.Name     `xml:"soap:Fault"`
	Code    string       `xml:"faultcode"`
	String  string       `xml:"faultstring"`
	Detail  *FaultDetail `xml:"detail"` // left out when nil
}

// FaultDetail is the Sonos-specific part of a fault. Only some faults have one.
// The fields are in the order of the Sonos schema. The samples in the docs show the reverse.
//
// See: https://docs.sonos.com/docs/error-handling
type FaultDetail struct {
	SonosError    int    `xml:"http://www.sonos.com/Services/1.1 SonosError"`
	ExceptionInfo string `xml:"http://www.sonos.com/Services/1.1 ExceptionInfo"`
}

func (f *Fault) Error() string {
	return f.Code + ": " + f.String
}

// ErrUnknown is a generic SOAP fault for unknown errors.
// It tells Sonos nothing about the cause.
var ErrUnknown = &Fault{
	Code:   "Server.ServiceUnknownError",
	String: "An unknown error occurred.",
}

// ErrNotLinked is the fault for a link code that has no login yet.
// It tells Sonos to ask again.
//
// See: https://docs.sonos.com/docs/getdeviceauthtoken
var ErrNotLinked = &Fault{
	Code:   "Client.NOT_LINKED_RETRY",
	String: "No login with this link code yet.",
	Detail: &FaultDetail{SonosError: 5, ExceptionInfo: "NOT_LINKED_RETRY"},
}

// ErrLoginUnsupported is the fault for a request without a token.
// The Sonos docs name no fault for this case. This is the one that Bonob sends.
var ErrLoginUnsupported = &Fault{
	Code:   "Client.LoginUnsupported",
	String: "Missing credentials.",
}

// ErrLoginUnauthorized is the fault for a token that gonos does not accept.
//
// See: https://docs.sonos.com/docs/use-authentication-tokens
var ErrLoginUnauthorized = &Fault{
	Code:   "Client.LoginUnauthorized",
	String: "Failed to authenticate. Reauthorize the account in the Sonos app.",
}

// ErrItemNotFound is the fault for an ID that names no item.
//
// See: https://docs.sonos.com/docs/error-handling
var ErrItemNotFound = &Fault{
	Code:   "Client.ItemNotFound",
	String: "The requested item does not exist.",
}
