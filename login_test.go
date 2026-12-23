package main

import (
	"bytes"
	"crypto/md5"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func passwordHash(password, salt string) string {
	return fmt.Sprintf("%x", md5.Sum([]byte(password+salt)))
}

// newFakeSubsonic starts a Subsonic server that accepts a single login.
func newFakeSubsonic(t *testing.T, user, password string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("p") {
			t.Error("password sent to Subsonic")
		}
		if q.Get("u") != user || q.Get("t") != passwordHash(password, q.Get("s")) {
			io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
			return
		}
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newLoginServer returns a server that uses the Subsonic server at subsonicURL.
func newLoginServer(t *testing.T, subsonicURL string) *server {
	t.Helper()
	s, err := newServer(config{subsonicURL: testURL(t, subsonicURL), secret: bytes.Repeat([]byte{1}, secretSize)})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// postLogin posts form to target on s.
func postLogin(s *server, target string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	return rec
}

func TestLoginPage(t *testing.T) {
	// Arrange
	s := new(server)
	target := "/login?linkCode=" + s.linkCodes.create()
	rec := httptest.NewRecorder()

	// Act
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

	// Assert
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want %d", rec.Code, http.StatusOK)
	}
	wantHeaders := map[string]string{
		"Content-Type":            "text/html; charset=utf-8",
		"Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'",
		"Cache-Control":           "no-store",
		"Referrer-Policy":         "no-referrer",
	}
	for name, want := range wantHeaders {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	// A form without an action posts to its own URL, which holds the link code.
	body := rec.Body.String()
	for _, want := range []string{`<form method="post">`, `name="username"`, `name="password"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body does not contain %s", want)
		}
	}
}

func TestLoginPageRejectsLinkCode(t *testing.T) {
	// Arrange
	rec := httptest.NewRecorder()

	// Act
	new(server).routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/login?linkCode=abc", nil))

	// Assert
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if strings.Contains(rec.Body.String(), "<form") {
		t.Error("form shown, want none")
	}
}

func TestLogin(t *testing.T) {
	tests := []struct {
		name     string
		query    string // follows the link code in the URL
		form     url.Values
		want     int
		wantForm bool
	}{
		{"accepted", "", url.Values{"username": {"bob"}, "password": {"sesame"}}, http.StatusOK, false},
		{"wrong password", "", url.Values{"username": {"bob"}, "password": {"wrong"}}, http.StatusForbidden, true},
		{"unknown user", "", url.Values{"username": {"eve"}, "password": {"sesame"}}, http.StatusForbidden, true},
		{"no password", "", url.Values{"username": {"bob"}}, http.StatusBadRequest, true},
		{"login in the URL", "&username=bob&password=sesame", nil, http.StatusBadRequest, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			subsonic := newFakeSubsonic(t, "bob", "sesame")
			s := newLoginServer(t, subsonic.URL)
			code := s.linkCodes.create()

			// Act
			rec := postLogin(s, "/login?linkCode="+code+tt.query, tt.form)

			// Assert
			if rec.Code != tt.want {
				t.Errorf("status %d, want %d", rec.Code, tt.want)
			}
			if got := strings.Contains(rec.Body.String(), "<form"); got != tt.wantForm {
				t.Errorf("form shown = %t, want %t", got, tt.wantForm)
			}
			// After a failed login the code keeps waiting, so the form can be sent again.
			if got, want := s.linkCodes.pending(code), tt.want != http.StatusOK; got != want {
				t.Errorf("link code pending = %t, want %t", got, want)
			}
		})
	}
}

func TestLoginSealsCredentials(t *testing.T) {
	// Arrange
	subsonic := newFakeSubsonic(t, "bob", "sesame")
	s := newLoginServer(t, subsonic.URL)
	code := s.linkCodes.create()

	// Act
	postLogin(s, "/login?linkCode="+code, url.Values{"username": {"bob"}, "password": {"sesame"}})
	token, ok := s.linkCodes.take(code)

	// Assert
	if !ok {
		t.Fatal("no token for the link code")
	}
	creds, err := s.tokens.open(token)
	if err != nil {
		t.Fatal(err)
	}
	if creds.User != "bob" || creds.Hash != passwordHash("sesame", creds.Salt) {
		t.Errorf("token holds %+v, want the login of bob", creds)
	}
}

func TestLoginRejectsLinkCode(t *testing.T) {
	// Arrange: a Subsonic server that must not be asked
	subsonic := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("Subsonic server asked, want the link code checked first")
	}))
	t.Cleanup(subsonic.Close)
	s := newLoginServer(t, subsonic.URL)
	used := s.linkCodes.create()
	s.linkCodes.bind(used, "token")

	tests := []struct {
		name   string
		target string
	}{
		{"no code", "/login"},
		{"unknown code", "/login?linkCode=abc"},
		{"used code", "/login?linkCode=" + used},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			rec := postLogin(s, tt.target, url.Values{"username": {"bob"}, "password": {"sesame"}})

			// Assert
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if strings.Contains(rec.Body.String(), "<form") {
				t.Error("form shown, want none")
			}
		})
	}
}

func TestLoginLinkCodeUsedMeanwhile(t *testing.T) {
	// Arrange: another login takes the link code while Subsonic checks this one
	var s *server
	var code string
	subsonic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.linkCodes.bind(code, "first")
		io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
	}))
	t.Cleanup(subsonic.Close)
	s = newLoginServer(t, subsonic.URL)
	code = s.linkCodes.create()

	// Act
	rec := postLogin(s, "/login?linkCode="+code, url.Values{"username": {"bob"}, "password": {"sesame"}})

	// Assert
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if got, _ := s.linkCodes.take(code); got != "first" {
		t.Errorf("token = %q, want %q", got, "first")
	}
}

func TestLoginSubsonicUnavailable(t *testing.T) {
	// Arrange: a Subsonic server that refuses the connection
	subsonic := httptest.NewServer(nil)
	subsonic.Close()
	s := newLoginServer(t, subsonic.URL)
	code := s.linkCodes.create()

	// Act
	rec := postLogin(s, "/login?linkCode="+code, url.Values{"username": {"bob"}, "password": {"sesame"}})

	// Assert
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status %d, want %d", rec.Code, http.StatusBadGateway)
	}
	if !strings.Contains(rec.Body.String(), "<form") {
		t.Error("form not shown, want it for another try")
	}
	if !s.linkCodes.pending(code) {
		t.Error("link code not waiting, want it for another try")
	}
}
