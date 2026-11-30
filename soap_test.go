package main

import (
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
