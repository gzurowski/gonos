package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
	"github.com/gzurowski/gonos/internal/subsonic"
)

func TestAuthorize(t *testing.T) {
	// Arrange
	s := &server{tokens: newTestTokenSealer(t, 1)}

	// Act
	got, err := s.authorize(storedToken)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if got != testCreds {
		t.Errorf("credentials = %+v, want %+v", got, testCreds)
	}
}

func TestAuthorizeRejects(t *testing.T) {
	tests := []struct {
		name   string
		secret byte
		token  string
		want   error
	}{
		{"no token", 1, "", smapi.ErrLoginUnsupported},
		{"token of another secret", 2, storedToken, smapi.ErrLoginUnauthorized},
		{"not a token", 1, "not a token", smapi.ErrLoginUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := &server{tokens: newTestTokenSealer(t, tt.secret)}

			// Act
			got, err := s.authorize(tt.token)

			// Assert
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if got != (subsonic.Credentials{}) {
				t.Errorf("credentials = %+v, want none", got)
			}
		})
	}
}

func TestBearerToken(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{"no header", "", ""},
		{"token only", "abc", "abc"},
		{"with Bearer", "Bearer abc", "abc"},
		{"lower-case scheme", "bearer abc", "abc"},
		{"upper-case scheme", "BEARER abc", "abc"},
		{"several spaces", "Bearer   abc", "abc"},
		// Only Bearer is removed, so authorize rejects the whole value.
		{"other scheme", "Basic abc", "Basic abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				r.Header.Set("Authorization", tt.header)
			}

			// Act
			got := bearerToken(r)

			// Assert
			if got != tt.want {
				t.Errorf("token = %q, want %q", got, tt.want)
			}
		})
	}
}
