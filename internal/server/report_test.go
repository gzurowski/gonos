package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleReport(t *testing.T) {
	const report = `{"items":[{"objectId":"track:42","type":"final","durationPlayedMillis":45000}]}`
	atLimit := report + strings.Repeat(" ", maxRequestSize-len(report))
	tests := []struct {
		name          string
		authorization string
		body          string
		want          int
	}{
		{"report", storedToken, report, http.StatusOK},
		{"token with the Bearer scheme", "Bearer " + storedToken, report, http.StatusOK},
		{"no token", "", report, http.StatusUnauthorized},
		{"bad token", "not-a-token", report, http.StatusUnauthorized},
		{"no token and invalid JSON", "", "items", http.StatusUnauthorized},
		{"no JSON", storedToken, "items", http.StatusBadRequest},
		{"two reports", storedToken, report + report, http.StatusBadRequest},
		{"trailing text", storedToken, report + " extra", http.StatusBadRequest},
		{"body at the limit", storedToken, atLimit, http.StatusOK},
		{"trailing space over the limit", storedToken, atLimit + " ", http.StatusBadRequest},
		{"body over the limit", storedToken, `{"items":[` + strings.Repeat(" ", maxRequestSize) + `]}`, http.StatusBadRequest},
	}
	s := newTestServer(t, "https://gonos.example.com")
	s.tokens = newTestTokenSealer(t, 1)
	h := s.handler()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/report/timePlayed", strings.NewReader(tt.body))
			if tt.authorization != "" {
				req.Header.Set("Authorization", tt.authorization)
			}

			// Act
			h.ServeHTTP(rec, req)

			// Assert
			if rec.Code != tt.want {
				t.Errorf("status %d, want %d", rec.Code, tt.want)
			}
			if tt.want == http.StatusOK && rec.Body.Len() != 0 {
				t.Errorf("body = %q, want an empty body", rec.Body)
			}
			if tt.want == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("WWW-Authenticate = %q, want %q", rec.Header().Get("WWW-Authenticate"), "Bearer")
			}
		})
	}
}
