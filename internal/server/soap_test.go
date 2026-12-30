package server

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gzurowski/gonos/internal/subsonic"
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

// searchRequest returns the SOAP body of a search request.
func searchRequest(id, term string, index, count int) string {
	return `<search xmlns="http://www.sonos.com/Services/1.1"><id>` + id + `</id><term>` + term + `</term>` +
		`<index>` + strconv.Itoa(index) + `</index><count>` + strconv.Itoa(count) + `</count></search>`
}

// rateItemRequest returns the SOAP body of a rateItem request.
func rateItemRequest(id string, rating int) string {
	return `<rateItem xmlns="http://www.sonos.com/Services/1.1"><id>` + id + `</id>` +
		`<rating>` + strconv.Itoa(rating) + `</rating></rateItem>`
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

func TestHandleSOAPBodyLimit(t *testing.T) {
	// Arrange
	s := newTestServer(t, "https://gonos.example.com")
	s.tokens = newTestTokenSealer(t, 1)
	h := s.handler()
	code := s.linkCodes.create()
	s.linkCodes.bind(code, storedToken)
	body := soapEnvelope(`<getDeviceAuthToken><linkCode>` + code + `</linkCode></getDeviceAuthToken>`)
	atLimit := body + strings.Repeat(" ", maxRequestSize-len(body))
	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(body)))
		return rec
	}

	// Act
	oversized := post(atLimit + " ")
	valid := post(atLimit)

	// Assert: only the valid request can use the one-time link code.
	if oversized.Code != http.StatusInternalServerError {
		t.Errorf("over the limit: status %d, want %d", oversized.Code, http.StatusInternalServerError)
	}
	if want := "<faultcode>Server.ServiceUnknownError</faultcode>"; !strings.Contains(oversized.Body.String(), want) {
		t.Errorf("over the limit: want the SOAP fault %s", want)
	}
	if valid.Code != http.StatusOK {
		t.Errorf("at the limit: status %d, want %d", valid.Code, http.StatusOK)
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
		{"search, no token", soapEnvelope(searchRequest("artists", "cla", 0, 100)), "", "Client.LoginUnsupported"},
		{"rateItem, no token", soapEnvelope(rateItemRequest("track:42", 101)), "", "Client.LoginUnsupported"},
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
			want := "<getMetadataResult><index>1</index><count>2</count>"
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("body = %s, want it to contain %s", rec.Body, want)
			}
		})
	}
}

func TestHandleSOAPGetMetadataRecursive(t *testing.T) {
	// Arrange: a directory with a directory and a song
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","directory":{"id":"al-3","name":"The Clash","child":[`+
			`{"id":"al-4","title":"Give 'Em Enough Rope","isDir":true},{"id":"42","title":"Janie Jones","isDir":false}]}}}`)
	}))
	defer srv.Close()
	s := &server{tokens: newTestTokenSealer(t, 1), subsonic: newTestSubsonicClient(t, srv.URL)}
	rec := httptest.NewRecorder()
	body := soapEnvelopeWithToken(storedToken, `<getMetadata xmlns="http://www.sonos.com/Services/1.1"><id>directory:al-3</id>`+
		`<index>0</index><count>100</count><recursive>true</recursive></getMetadata>`)
	req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(body))

	// Act
	s.routes().ServeHTTP(rec, req)

	// Assert: the flag of the request leaves the directory out
	if rec.Code != http.StatusOK {
		t.Errorf("status %d, want %d", rec.Code, http.StatusOK)
	}
	if want := "<getMetadataResult><index>0</index><count>1</count><total>1</total><mediaMetadata><id>track:42</id>"; !strings.Contains(rec.Body.String(), want) {
		t.Errorf("body = %s, want it to contain %s", rec.Body, want)
	}
}

func TestHandleSOAPGetMediaURI(t *testing.T) {
	getTrack := `<getMediaURI xmlns="http://www.sonos.com/Services/1.1"><id>track:42</id></getMediaURI>`
	tests := []struct {
		name       string
		token      string
		wantStatus int
		want       string
	}{
		{
			"the player gets its token back", storedToken, http.StatusOK,
			"<getMediaURIResult>https://gonos.example.com/stream/42</getMediaURIResult>" +
				"<httpHeaders><httpHeader><header>authorization</header><value>" + storedToken + "</value></httpHeader></httpHeaders>",
		},
		{
			"a token that gonos cannot open is not sent back", "not a token", http.StatusInternalServerError,
			"<faultcode>Client.LoginUnauthorized</faultcode>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := newTestServer(t, "https://gonos.example.com")
			s.tokens = newTestTokenSealer(t, 1)
			rec := httptest.NewRecorder()
			body := soapEnvelopeWithToken(tt.token, getTrack)
			req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(body))

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert
			if rec.Code != tt.wantStatus {
				t.Errorf("status %d, want %d", rec.Code, tt.wantStatus)
			}
			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("body = %s, want it to contain %s", rec.Body, tt.want)
			}
		})
	}
}

func TestHandleSOAPGetMediaMetadata(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","song":{"id":"42","title":"Janie Jones"}}}`)
	}))
	defer srv.Close()
	s := &server{tokens: newTestTokenSealer(t, 1), subsonic: newTestSubsonicClient(t, srv.URL)}
	rec := httptest.NewRecorder()
	body := soapEnvelopeWithToken(storedToken, `<getMediaMetadata xmlns="http://www.sonos.com/Services/1.1"><id>track:42</id></getMediaMetadata>`)
	req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(body))

	// Act
	s.routes().ServeHTTP(rec, req)

	// Assert
	if rec.Code != http.StatusOK {
		t.Errorf("status %d, want %d", rec.Code, http.StatusOK)
	}
	if want := "<getMediaMetadataResult><id>track:42</id><itemType>track</itemType><title>Janie Jones</title>"; !strings.Contains(rec.Body.String(), want) {
		t.Errorf("body = %s, want it to contain %s", rec.Body, want)
	}
}

func TestHandleSOAPGetExtendedMetadata(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","song":{"id":"42","title":"Janie Jones","coverArt":"al-2"}}}`)
	}))
	defer srv.Close()
	publicURL := testURL(t, "https://gonos.example.com/music")
	handler, err := New(publicURL, newTestSubsonicClient(t, srv.URL), testSecret(1))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	body := soapEnvelopeWithToken(storedToken, `<getExtendedMetadata xmlns="http://www.sonos.com/Services/1.1"><id>track:42</id></getExtendedMetadata>`)
	req := httptest.NewRequest(http.MethodPost, "/music/ws/sonos", strings.NewReader(body))

	// Act
	handler.ServeHTTP(rec, req)

	// Assert
	if rec.Code != http.StatusOK {
		t.Errorf("status %d, want %d", rec.Code, http.StatusOK)
	}
	if want := "<getExtendedMetadataResult><mediaMetadata><id>track:42</id><itemType>track</itemType><title>Janie Jones</title>"; !strings.Contains(rec.Body.String(), want) {
		t.Errorf("body = %s, want it to contain %s", rec.Body, want)
	}
	want := "<albumArtURI>https://gonos.example.com/music/art/sealed(bob,abc,def,al-2)/size/180</albumArtURI>"
	if got := openSealedCovers(t, newTestArtSealer(t, 1), rec.Body.String()); !strings.Contains(got, want) {
		t.Errorf("body = %s, want it to contain %s", got, want)
	}
}

func TestHandleSOAPSearch(t *testing.T) {
	// Arrange
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("query")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","searchResult3":{"artist":[{"id":"42","name":"Drum & Bass Arena"}]}}}`)
	}))
	defer srv.Close()
	s := &server{tokens: newTestTokenSealer(t, 1), subsonic: newTestSubsonicClient(t, srv.URL)}
	rec := httptest.NewRecorder()
	body := soapEnvelopeWithToken(storedToken, searchRequest("artists", "Drum &amp; Bass", 0, 100))
	req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(body))

	// Act
	s.routes().ServeHTTP(rec, req)

	// Assert: Subsonic gets the term of the request
	if rec.Code != http.StatusOK {
		t.Errorf("status %d, want %d", rec.Code, http.StatusOK)
	}
	if want := "Drum & Bass"; gotQuery != want {
		t.Errorf("query = %q, want %q", gotQuery, want)
	}
	if want := "<searchResult><index>0</index><count>1</count><total>1</total><mediaCollection><id>artist:42</id>"; !strings.Contains(rec.Body.String(), want) {
		t.Errorf("body = %s, want it to contain %s", rec.Body, want)
	}
}

func TestHandleSOAPRateItem(t *testing.T) {
	// Arrange
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	defer srv.Close()
	s := &server{tokens: newTestTokenSealer(t, 1), subsonic: newTestSubsonicClient(t, srv.URL)}
	rec := httptest.NewRecorder()
	body := soapEnvelopeWithToken(storedToken, rateItemRequest("track:42", 101))
	req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(body))

	// Act
	s.routes().ServeHTTP(rec, req)

	// Assert: Subsonic gets the call for the rating of the request
	if rec.Code != http.StatusOK {
		t.Errorf("status %d, want %d", rec.Code, http.StatusOK)
	}
	if want := "/rest/star"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
	if want := "<rateItemResult><shouldSkip>false</shouldSkip></rateItemResult>"; !strings.Contains(rec.Body.String(), want) {
		t.Errorf("body = %s, want it to contain %s", rec.Body, want)
	}
}

func TestHandleSOAPAddsToRequestLine(t *testing.T) {
	getPage := getMetadataRequest("root", 0, 100)
	tests := []struct {
		name          string
		body          string
		authorization string // the HTTP header
		want          string // where the token was found
	}{
		{"token in the SOAP header", soapEnvelopeWithToken(storedToken, getPage), "", "soap_header"},
		{"token in Authorization", soapEnvelope(getPage), "Bearer " + storedToken, "authorization"},
		{"token in both", soapEnvelopeWithToken(storedToken, getPage), "Bearer " + storedToken, "soap_header"},
		{"no token", soapEnvelope(getPage), "", "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var buf bytes.Buffer
			s := &server{tokens: newTestTokenSealer(t, 1)}
			h := logRequests(newTestLogger(&buf), s.routes())
			req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(tt.body))
			if tt.authorization != "" {
				req.Header.Set("Authorization", tt.authorization)
			}

			// Act
			h.ServeHTTP(httptest.NewRecorder(), req)

			// Assert
			line := buf.String()
			if want := " op=getMetadata token_from=" + tt.want + "\n"; !strings.HasSuffix(line, want) {
				t.Errorf("log line = %s, want it to end with %q", line, want)
			}
			if strings.Contains(line, storedToken) {
				t.Errorf("log line = %s, want it without the token", line)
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

func TestHandleSOAPSubsonicError(t *testing.T) {
	tests := []struct {
		name string
		body string
		code int
		want string
	}{
		{"wrong credentials", searchRequest("tracks", "song", 0, 10), subsonic.CodeWrongCredentials, "Client.LoginUnauthorized"},
		{"not found", getMetadataRequest("album:42", 0, 10), subsonic.CodeNotFound, "Client.ItemNotFound"},
		{"unknown error", rateItemRequest("track:42", 101), 10, "Server.ServiceUnknownError"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"subsonic-response":{"status":"failed","error":{"code":%d,"message":"private detail"}}}`, tt.code)
			}))
			defer srv.Close()
			s := &server{tokens: newTestTokenSealer(t, 1), subsonic: newTestSubsonicClient(t, srv.URL)}
			rec := httptest.NewRecorder()
			body := soapEnvelopeWithToken(storedToken, tt.body)
			req := httptest.NewRequest(http.MethodPost, "/ws/sonos", strings.NewReader(body))

			// Act
			s.routes().ServeHTTP(rec, req)

			// Assert
			if rec.Code != http.StatusInternalServerError {
				t.Errorf("status %d, want %d", rec.Code, http.StatusInternalServerError)
			}
			if want := "<faultcode>" + tt.want + "</faultcode>"; !strings.Contains(rec.Body.String(), want) {
				t.Errorf("body = %s, want it to contain %s", rec.Body, want)
			}
			if strings.Contains(rec.Body.String(), "private detail") {
				t.Errorf("SOAP fault exposes the Subsonic error message: %s", rec.Body)
			}
		})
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
