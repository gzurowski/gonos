package main

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// soapEnvelope wraps the given body in a SOAP envelope.
func soapEnvelope(body string) string {
	return `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` + body + `</s:Body></s:Envelope>`
}

func TestReadRequest(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"compact", soapEnvelope(`<getLastUpdate xmlns="http://www.sonos.com/Services/1.1"/>`), "getLastUpdate"},
		{"with declaration, header and whitespace", `<?xml version="1.0" encoding="utf-8"?>
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/">
  <soap:Header>
    <credentials xmlns="http://www.sonos.com/Services/1.1"><deviceProvider>Sonos</deviceProvider></credentials>
  </soap:Header>
  <soap:Body>
    <getMetadata xmlns="http://www.sonos.com/Services/1.1"><id>root</id></getMetadata>
  </soap:Body>
</soap:Envelope>`, "getMetadata"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			req, err := readRequest(strings.NewReader(tt.input))

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if got := req.XMLName.Local; got != tt.want {
				t.Errorf("operation = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadRequestRejects(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"not XML", "hello"},
		{"other root element", `<html><Body><getLastUpdate/></Body></html>`},
		{"envelope without SOAP namespace", `<Envelope><Body><getLastUpdate/></Body></Envelope>`},
		{"empty body", soapEnvelope("")},
		{"two requests", soapEnvelope(`<getMetadata><id>root</id></getMetadata><getLastUpdate/>`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := readRequest(strings.NewReader(tt.input))

			// Assert
			if err == nil {
				t.Error("no error, want one")
			}
		})
	}
}

func TestWriteSOAP(t *testing.T) {
	// Arrange
	rec := httptest.NewRecorder()
	f := &fault{Code: "Client.ItemNotFound", String: "The requested item does not exist."}

	// Act
	writeSOAP(rec, http.StatusInternalServerError, f)

	// Assert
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

func TestHandleSOAP(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"getAppLink", `<getAppLink xmlns="http://www.sonos.com/Services/1.1"><householdId>Sonos_1</householdId></getAppLink>`, "<getAppLinkResponse "},
		{"getLastUpdate", `<getLastUpdate xmlns="http://www.sonos.com/Services/1.1"/>`, "<getLastUpdateResponse "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := newTestServer(t, "https://gonos.example.com")
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(soapEnvelope(tt.body)))

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert
			if rec.Code != http.StatusOK {
				t.Errorf("status %d, want %d", rec.Code, http.StatusOK)
			}
			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("body = %s, want it to contain %s", rec.Body, tt.want)
			}
		})
	}
}

func TestHandleSOAPRejects(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"not SOAP", "hello"},
		{"unknown operation", soapEnvelope(`<getNothing/>`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(tt.body))

			// Act
			new(server).routes().ServeHTTP(rec, req)

			// Assert
			if rec.Code != http.StatusInternalServerError {
				t.Errorf("status %d, want %d", rec.Code, http.StatusInternalServerError)
			}
			if want := "<faultcode>Server.ServiceUnknownError</faultcode>"; !strings.Contains(rec.Body.String(), want) {
				t.Errorf("body = %s, want it to contain %s", rec.Body, want)
			}
		})
	}
}

func TestWriteSOAPEncodeError(t *testing.T) {
	// Arrange
	rec := httptest.NewRecorder()

	// Act
	writeSOAP(rec, http.StatusOK, make(chan int))

	// Assert
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "Envelope") {
		t.Errorf("body = %q, want no envelope", rec.Body)
	}
}
