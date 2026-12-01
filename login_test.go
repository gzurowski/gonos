package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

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

// postLogin posts form to target on a server that uses the Subsonic server at subsonicURL.
func postLogin(t *testing.T, subsonicURL, target string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	s := &server{subsonic: newTestSubsonicClient(t, subsonicURL)}
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, req)
	return rec
}

func TestLoginPage(t *testing.T) {
	// Arrange
	h := new(server).routes()
	rec := httptest.NewRecorder()

	// Act
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/login?linkCode=abc", nil))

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

func TestLogin(t *testing.T) {
	tests := []struct {
		name     string
		target   string
		form     url.Values
		want     int
		wantForm bool
	}{
		{"accepted", "/login?linkCode=abc", url.Values{"username": {"bob"}, "password": {"sesame"}}, http.StatusOK, false},
		{"wrong password", "/login?linkCode=abc", url.Values{"username": {"bob"}, "password": {"wrong"}}, http.StatusForbidden, true},
		{"unknown user", "/login?linkCode=abc", url.Values{"username": {"eve"}, "password": {"sesame"}}, http.StatusForbidden, true},
		{"no password", "/login?linkCode=abc", url.Values{"username": {"bob"}}, http.StatusBadRequest, true},
		{"login in the URL", "/login?username=bob&password=sesame", nil, http.StatusBadRequest, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			subsonic := newFakeSubsonic(t, "bob", "sesame")

			// Act
			rec := postLogin(t, subsonic.URL, tt.target, tt.form)

			// Assert
			if rec.Code != tt.want {
				t.Errorf("status %d, want %d", rec.Code, tt.want)
			}
			if got := strings.Contains(rec.Body.String(), "<form"); got != tt.wantForm {
				t.Errorf("form shown = %t, want %t", got, tt.wantForm)
			}
		})
	}
}

func TestLoginSubsonicUnavailable(t *testing.T) {
	// Arrange: a Subsonic server that refuses the connection
	subsonic := httptest.NewServer(nil)
	subsonic.Close()

	// Act
	rec := postLogin(t, subsonic.URL, "/login?linkCode=abc", url.Values{"username": {"bob"}, "password": {"sesame"}})

	// Assert
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status %d, want %d", rec.Code, http.StatusBadGateway)
	}
	if !strings.Contains(rec.Body.String(), "<form") {
		t.Error("form not shown, want it for another try")
	}
}
