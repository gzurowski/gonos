package smapi_test

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
)

// soapEnvelope wraps the given body in a SOAP envelope.
func soapEnvelope(body string) string {
	return `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` + body + `</s:Body></s:Envelope>`
}

// soapEnvelopeWithToken wraps the given body in a SOAP envelope
// whose header carries the token the way Sonos sends it.
func soapEnvelopeWithToken(token, body string) string {
	return `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Header>` +
		`<credentials xmlns="http://www.sonos.com/Services/1.1"><deviceProvider>Sonos</deviceProvider>` +
		`<loginToken><token>` + token + `</token><key>alwaysReauthenticate</key>` +
		`<householdId>Sonos_1</householdId></loginToken></credentials>` +
		`</s:Header><s:Body>` + body + `</s:Body></s:Envelope>`
}

func TestReadRequest(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantOp    string
		wantToken string
	}{
		{"compact", soapEnvelope(`<getLastUpdate xmlns="http://www.sonos.com/Services/1.1"/>`), "getLastUpdate", ""},
		{"trailing whitespace", soapEnvelope(`<getLastUpdate/>`) + " \t\r\n", "getLastUpdate", ""},
		{"with declaration, header and whitespace", `<?xml version="1.0" encoding="utf-8"?>
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/">
  <soap:Header>
    <credentials xmlns="http://www.sonos.com/Services/1.1"><deviceProvider>Sonos</deviceProvider></credentials>
  </soap:Header>
  <soap:Body>
    <getMetadata xmlns="http://www.sonos.com/Services/1.1"><id>root</id></getMetadata>
  </soap:Body>
</soap:Envelope>`, "getMetadata", ""},
		{"with token", soapEnvelopeWithToken("abc", `<getMetadata xmlns="http://www.sonos.com/Services/1.1"><id>root</id></getMetadata>`), "getMetadata", "abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			req, token, err := smapi.ReadRequest(strings.NewReader(tt.input))

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if got := req.XMLName.Local; got != tt.wantOp {
				t.Errorf("operation = %q, want %q", got, tt.wantOp)
			}
			if token != tt.wantToken {
				t.Errorf("token = %q, want %q", token, tt.wantToken)
			}
		})
	}
}

func TestReadRequestRejects(t *testing.T) {
	valid := soapEnvelope(`<getLastUpdate/>`)
	tests := []struct {
		name  string
		input string
	}{
		{"not XML", "hello"},
		{"other root element", `<html><Body><getLastUpdate/></Body></html>`},
		{"envelope without SOAP namespace", `<Envelope><Body><getLastUpdate/></Body></Envelope>`},
		{"empty body", soapEnvelope("")},
		{"two requests", soapEnvelope(`<getMetadata><id>root</id></getMetadata><getLastUpdate/>`)},
		{"two envelopes", valid + valid},
		{"trailing text", valid + " extra"},
		{"trailing comment", valid + "<!-- end -->"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, _, err := smapi.ReadRequest(strings.NewReader(tt.input))

			// Assert
			if err == nil {
				t.Error("no error, want one")
			}
		})
	}
}

func TestReadRequestErrorOmitsValue(t *testing.T) {
	// Arrange: an index that is not a number
	input := soapEnvelope(`<getMetadata><id>root</id><index>secret</index><count>1</count></getMetadata>`)

	// Act
	_, _, err := smapi.ReadRequest(strings.NewReader(input))

	// Assert
	if err == nil {
		t.Fatal("no error, want one")
	}
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v, want it without the value from the request", err)
	}
}

func TestWrite(t *testing.T) {
	// Arrange
	rec := httptest.NewRecorder()
	f := &smapi.Fault{Code: "Client.ItemNotFound", String: "The requested item does not exist."}

	// Act
	err := smapi.Write(rec, http.StatusInternalServerError, f)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := xml.Header +
		`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body>` +
		`<soap:Fault><faultcode>Client.ItemNotFound</faultcode>` +
		`<faultstring>The requested item does not exist.</faultstring></soap:Fault>` +
		`</soap:Body></soap:Envelope>`
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if got, want := rec.Header().Get("Content-Type"), "text/xml; charset=utf-8"; got != want {
		t.Errorf("Content-Type = %q, want %q", got, want)
	}
	if got, want := rec.Header().Get("Content-Length"), strconv.Itoa(len(want)); got != want {
		t.Errorf("Content-Length = %q, want %q", got, want)
	}
}

func TestWriteEncodeError(t *testing.T) {
	// Arrange
	rec := httptest.NewRecorder()

	// Act: a channel has no XML form
	err := smapi.Write(rec, http.StatusOK, make(chan int))

	// Assert: nothing is sent, so the caller can still send an error
	if err == nil {
		t.Error("no error, want one")
	}
	if len(rec.Header()) != 0 || rec.Body.Len() != 0 {
		t.Errorf("sent header %v and body %q, want nothing", rec.Header(), rec.Body)
	}
}
