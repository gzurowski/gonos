package main

import (
	"bytes"
	"strings"
	"testing"
)

// storedToken holds the credentials bob, abc, def, sealed with the secret of newTestTokenSealer(t, 1).
// Sonos keeps tokens: if a change stops this one from opening, every household has to link again.
const storedToken = "yUhgy1vqkpHwl5lRyqHrHpGppZiwl3d2VpGeSEJLRySNf7CE5UekSmQX68batBUblJpVatZA1ijgpbJwZxBhkorppvI"

// newTestTokenSealer returns a sealer whose secret is the byte b, repeated.
func newTestTokenSealer(t *testing.T, b byte) *tokenSealer {
	t.Helper()
	ts, err := newTokenSealer(bytes.Repeat([]byte{b}, secretSize))
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func TestSealOpen(t *testing.T) {
	// Arrange
	ts := newTestTokenSealer(t, 1)
	want := credentials{user: "bob", hash: "abc", salt: "def"}

	// Act
	token, err := ts.seal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ts.open(token)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("credentials = %+v, want %+v", got, want)
	}
}

func TestOpenStoredToken(t *testing.T) {
	// Arrange
	ts := newTestTokenSealer(t, 1)

	// Act
	got, err := ts.open(storedToken)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := (credentials{user: "bob", hash: "abc", salt: "def"}); got != want {
		t.Errorf("credentials = %+v, want %+v", got, want)
	}
}

func TestOpenRejects(t *testing.T) {
	tests := []struct {
		name   string
		secret byte
		token  string
	}{
		{"another secret", 2, storedToken},
		{"not base64", 1, "not a token"},
		// I and J differ only in bits that the last character does not use.
		{"stray bits in the last character", 1, strings.TrimSuffix(storedToken, "I") + "J"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ts := newTestTokenSealer(t, tt.secret)

			// Act
			_, err := ts.open(tt.token)

			// Assert
			if err == nil {
				t.Error("no error, want one")
			}
		})
	}
}
