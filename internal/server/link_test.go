package server

import (
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestLinkCodesCreate(t *testing.T) {
	// Arrange
	var lc linkCodes

	// Act
	a := lc.create()
	b := lc.create()

	// Assert
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(a) {
		t.Errorf("code = %q, want 32 hex characters", a)
	}
	if a == b {
		t.Errorf("code %q created twice, want a new one each time", a)
	}
}

func TestLinkCodesPending(t *testing.T) {
	// Arrange
	var lc linkCodes
	waiting := lc.create()
	bound := lc.create()
	lc.bind(bound, "token")

	tests := []struct {
		name string
		code string
		want bool
	}{
		{"waiting for its login", waiting, true},
		{"bound to a token", bound, false},
		{"unknown", "unknown", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := lc.pending(tt.code)

			// Assert
			if got != tt.want {
				t.Errorf("pending = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestLinkCodesBind(t *testing.T) {
	// Arrange
	var lc linkCodes
	code := lc.create()

	// Act
	first := lc.bind(code, "first")
	second := lc.bind(code, "second")
	unknown := lc.bind("unknown", "token")
	got, _ := lc.take(code)

	// Assert
	if !first {
		t.Error("pending code not bound")
	}
	if second {
		t.Error("code bound twice, want once")
	}
	if unknown {
		t.Error("unknown code bound")
	}
	if got != "first" {
		t.Errorf("token = %q, want %q", got, "first")
	}
}

func TestLinkCodesTake(t *testing.T) {
	// Arrange
	var lc linkCodes
	code := lc.create()

	// Act: Sonos asks before the login, after it, and once more
	_, early := lc.take(code)
	lc.bind(code, "token")
	got, ok := lc.take(code)
	_, again := lc.take(code)

	// Assert
	if early {
		t.Error("took a token before the login")
	}
	if !ok || got != "token" {
		t.Errorf("take = %q, %t, want %q, true", got, ok, "token")
	}
	if again {
		t.Error("took the token twice, want once")
	}
}

func TestLinkCodesTakeConcurrently(t *testing.T) {
	// Arrange
	var lc linkCodes
	code := lc.create()
	lc.bind(code, "token")

	// Act
	var taken atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, ok := lc.take(code); ok {
				taken.Add(1)
			}
		})
	}
	wg.Wait()

	// Assert
	if got := taken.Load(); got != 1 {
		t.Errorf("token taken %d times, want once", got)
	}
}

func TestLinkCodesExpire(t *testing.T) {
	tests := []struct {
		name string
		age  time.Duration
		want bool
	}{
		{"just before the end", linkCodeTTL - time.Nanosecond, true},
		{"at the end", linkCodeTTL, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The bubble has a fake clock, so the test does not wait.
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				var lc linkCodes
				pending := lc.create()
				bound := lc.create()
				lc.bind(bound, "token")

				// Act
				time.Sleep(tt.age)
				synctest.Wait() // until the timers that were due have run
				gotBind := lc.bind(pending, "token")
				_, gotTake := lc.take(bound)

				// Assert
				if gotBind != tt.want {
					t.Errorf("bind = %t, want %t", gotBind, tt.want)
				}
				if gotTake != tt.want {
					t.Errorf("take = %t, want %t", gotTake, tt.want)
				}
			})
		})
	}
}
