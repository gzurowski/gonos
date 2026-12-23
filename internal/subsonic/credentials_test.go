package subsonic

import "testing"

func TestPasswordHash(t *testing.T) {
	// Act: the example from the OpenSubsonic API reference
	got := passwordHash("sesame", "c19b2d")

	// Assert
	if want := "26719a1196d2a940705a59634eb18eab"; got != want {
		t.Errorf("hash = %q, want %q", got, want)
	}
}

func TestNewCredentials(t *testing.T) {
	// Act
	a := NewCredentials("bob", "sesame")
	b := NewCredentials("bob", "sesame")

	// Assert
	if a.User != "bob" {
		t.Errorf("user = %q, want %q", a.User, "bob")
	}
	if want := passwordHash("sesame", a.Salt); a.Hash != want {
		t.Errorf("hash = %q, want %q", a.Hash, want)
	}
	if a.Salt == b.Salt {
		t.Errorf("salt %q used twice, want a new one each time", a.Salt)
	}
}
