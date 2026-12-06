package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// storedSealedCover holds the credentials bob, abc, def and the cover art ID al-2,
// sealed with the secret of newTestArtSealer(t, 1).
// Sonos keeps cover URLs: if a change stops this one from opening, saved favourites lose their covers.
const storedSealedCover = "bdI8P62RR0OyLpAc-TCByK1cduSFgdd4ZDmGYpC212M9XAr8PHJ0eMIDcKnUCqzKr-NQwaj3W2Qmjbt-aRzUNwA_iYRiOA"

// newTestArtSealer returns a sealer whose secret is the byte b, repeated.
func newTestArtSealer(t *testing.T, b byte) *artSealer {
	t.Helper()
	as, err := newArtSealer(bytes.Repeat([]byte{b}, secretSize))
	if err != nil {
		t.Fatal(err)
	}
	return as
}

// sealedCoverInURL matches the sealed cover in a cover URL.
var sealedCoverInURL = regexp.MustCompile(`/art/[A-Za-z0-9_-]+/size/`)

// openSealedCovers returns s with the content in place of each sealed cover in a cover URL.
// A sealed cover differs in each run, so tests compare the content.
func openSealedCovers(t *testing.T, as *artSealer, s string) string {
	t.Helper()
	return sealedCoverInURL.ReplaceAllStringFunc(s, func(match string) string {
		sealedCover := strings.TrimSuffix(strings.TrimPrefix(match, "/art/"), "/size/")
		creds, coverArtID, err := as.open(sealedCover)
		if err != nil {
			t.Fatalf("open sealed cover: %v", err)
		}
		return fmt.Sprintf("/art/sealed(%s,%s,%s,%s)/size/", creds.user, creds.hash, creds.salt, coverArtID)
	})
}

func TestArtSealOpen(t *testing.T) {
	// Arrange
	as := newTestArtSealer(t, 1)
	wantCreds := credentials{user: "bob", hash: "abc", salt: "def"}
	wantID := "al-2"

	// Act
	sealedCover, err := as.seal(wantCreds, wantID)
	if err != nil {
		t.Fatal(err)
	}
	gotCreds, gotID, err := as.open(sealedCover)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if gotCreds != wantCreds || gotID != wantID {
		t.Errorf("open = %+v, %q, want %+v, %q", gotCreds, gotID, wantCreds, wantID)
	}
}

func TestArtOpenStoredSealedCover(t *testing.T) {
	// Arrange
	as := newTestArtSealer(t, 1)

	// Act
	gotCreds, gotID, err := as.open(storedSealedCover)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	wantCreds := credentials{user: "bob", hash: "abc", salt: "def"}
	if wantID := "al-2"; gotCreds != wantCreds || gotID != wantID {
		t.Errorf("open = %+v, %q, want %+v, %q", gotCreds, gotID, wantCreds, wantID)
	}
}

func TestArtOpenRejects(t *testing.T) {
	tests := []struct {
		name        string
		secret      byte
		sealedCover string
	}{
		{"another secret", 2, storedSealedCover},
		{"not base64", 1, "not a sealed cover"},
		// The two sealers have the same secret. With the same key too, a sealed cover would open as a token.
		{"a token", 1, storedToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			as := newTestArtSealer(t, tt.secret)

			// Act
			_, _, err := as.open(tt.sealedCover)

			// Assert
			if err == nil {
				t.Error("no error, want one")
			}
		})
	}
}
