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

// soapEnvelopeWithToken wraps the given body in a SOAP envelope
// whose header carries the token the way Sonos sends it.
func soapEnvelopeWithToken(token, body string) string {
	return `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Header>` +
		`<credentials xmlns="http://www.sonos.com/Services/1.1"><deviceProvider>Sonos</deviceProvider>` +
		`<loginToken><token>` + token + `</token><key>alwaysReauthenticate</key>` +
		`<householdId>Sonos_1</householdId></loginToken></credentials>` +
		`</s:Header><s:Body>` + body + `</s:Body></s:Envelope>`
}

// getMetadataRequest returns the SOAP body of a getMetadata request.
func getMetadataRequest(id string, index, count int) string {
	return `<getMetadata xmlns="http://www.sonos.com/Services/1.1"><id>` + id + `</id>` +
		`<index>` + strconv.Itoa(index) + `</index><count>` + strconv.Itoa(count) + `</count></getMetadata>`
}

func TestReadRequest(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantOp    string
		wantToken string
	}{
		{"compact", soapEnvelope(`<getLastUpdate xmlns="http://www.sonos.com/Services/1.1"/>`), "getLastUpdate", ""},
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
			req, token, err := readRequest(strings.NewReader(tt.input))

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
			_, _, err := readRequest(strings.NewReader(tt.input))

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
	_, _, err := readRequest(strings.NewReader(input))

	// Assert
	if err == nil {
		t.Fatal("no error, want one")
	}
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v, want it without the value from the request", err)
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

func TestNotLinkedFault(t *testing.T) {
	// Act
	got, err := xml.Marshal(errNotLinked)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<soap:Fault><faultcode>Client.NOT_LINKED_RETRY</faultcode>` +
		`<faultstring>No login with this link code yet.</faultstring><detail>` +
		`<SonosError xmlns="http://www.sonos.com/Services/1.1">5</SonosError>` +
		`<ExceptionInfo xmlns="http://www.sonos.com/Services/1.1">NOT_LINKED_RETRY</ExceptionInfo>` +
		`</detail></soap:Fault>`
	if string(got) != want {
		t.Errorf("fault = %s, want %s", got, want)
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

func TestHandleSOAPGetDeviceAuthToken(t *testing.T) {
	// Arrange
	s := &server{tokens: newTestTokenSealer(t, 1)}
	code := s.linkCodes.create()
	body := soapEnvelope(`<getDeviceAuthToken xmlns="http://www.sonos.com/Services/1.1">` +
		`<householdId>Sonos_1</householdId><linkCode>` + code + `</linkCode></getDeviceAuthToken>`)
	post := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(body)))
		return rec
	}

	// Act: Sonos asks before the login and after it
	early := post()
	s.linkCodes.bind(code, storedToken)
	linked := post()

	// Assert
	if early.Code != http.StatusInternalServerError {
		t.Errorf("before the login: status %d, want %d", early.Code, http.StatusInternalServerError)
	}
	if want := "<faultcode>Client.NOT_LINKED_RETRY</faultcode>"; !strings.Contains(early.Body.String(), want) {
		t.Errorf("before the login: body = %s, want it to contain %s", early.Body, want)
	}
	if linked.Code != http.StatusOK {
		t.Errorf("after the login: status %d, want %d", linked.Code, http.StatusOK)
	}
	if want := "<authToken>" + storedToken + "</authToken>"; !strings.Contains(linked.Body.String(), want) {
		t.Errorf("after the login: body = %s, want it to contain %s", linked.Body, want)
	}
}

func TestHandleSOAPRejectsToken(t *testing.T) {
	getRoot := getMetadataRequest("root", 0, 100)
	tests := []struct {
		name          string
		body          string
		authorization string // the HTTP header
		want          string // the fault code
	}{
		{"no token", soapEnvelope(getRoot), "", "Client.LoginUnsupported"},
		{"bad token in the SOAP header", soapEnvelopeWithToken("not a token", getRoot), "", "Client.LoginUnauthorized"},
		{"bad token in Authorization", soapEnvelope(getRoot), "Bearer not-a-token", "Client.LoginUnauthorized"},
		// The token in the SOAP header comes first, so the good one is not read.
		{"bad token in the SOAP header, good one in Authorization", soapEnvelopeWithToken("not a token", getRoot), storedToken, "Client.LoginUnauthorized"},
		// Without a token, a caller does not learn which operations exist.
		{"unknown operation, no token", soapEnvelope(`<getNothing/>`), "", "Client.LoginUnsupported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := &server{tokens: newTestTokenSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(tt.body))
			if tt.authorization != "" {
				req.Header.Set("Authorization", tt.authorization)
			}

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert
			if rec.Code != http.StatusInternalServerError {
				t.Errorf("status %d, want %d", rec.Code, http.StatusInternalServerError)
			}
			if want := "<faultcode>" + tt.want + "</faultcode>"; !strings.Contains(rec.Body.String(), want) {
				t.Errorf("body = %s, want it to contain %s", rec.Body, want)
			}
		})
	}
}

func TestHandleSOAPGetMetadata(t *testing.T) {
	getPage := getMetadataRequest("root", 1, 2)
	tests := []struct {
		name          string
		body          string
		authorization string // the HTTP header
	}{
		{"token in the SOAP header", soapEnvelopeWithToken(storedToken, getPage), ""},
		{"token in Authorization", soapEnvelope(getPage), "Bearer " + storedToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := &server{tokens: newTestTokenSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(tt.body))
			if tt.authorization != "" {
				req.Header.Set("Authorization", tt.authorization)
			}

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert: the page that the request asks for
			if rec.Code != http.StatusOK {
				t.Errorf("status %d, want %d", rec.Code, http.StatusOK)
			}
			want := "<getMetadataResult><index>1</index><count>2</count><total>" + strconv.Itoa(len(rootMenu)) + "</total>"
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("body = %s, want it to contain %s", rec.Body, want)
			}
		})
	}
}

func TestHandleSOAPGetMetadataNotFound(t *testing.T) {
	// Arrange
	s := &server{tokens: newTestTokenSealer(t, 1)}
	rec := httptest.NewRecorder()
	body := soapEnvelopeWithToken(storedToken, getMetadataRequest("nothing", 0, 100))
	req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(body))

	// Act
	s.routes().ServeHTTP(rec, req)

	// Assert
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if want := "<faultcode>Client.ItemNotFound</faultcode>"; !strings.Contains(rec.Body.String(), want) {
		t.Errorf("body = %s, want it to contain %s", rec.Body, want)
	}
}

func TestHandleSOAPRejects(t *testing.T) {
	tests := []struct {
		name          string
		body          string
		authorization string // the HTTP header
	}{
		{"not SOAP", "hello", ""},
		{"unknown operation", soapEnvelopeWithToken(storedToken, `<getNothing/>`), ""},
		{"unknown operation, token in Authorization", soapEnvelope(`<getNothing/>`), "Bearer " + storedToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := &server{tokens: newTestTokenSealer(t, 1)}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(tt.body))
			if tt.authorization != "" {
				req.Header.Set("Authorization", tt.authorization)
			}

			// Act
			s.routes().ServeHTTP(rec, req)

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
