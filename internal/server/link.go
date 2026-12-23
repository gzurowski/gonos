package server

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const (
	// linkCodeTTL is how long a link code is valid.
	linkCodeTTL  = 15 * time.Minute
	linkCodeSize = 16 // bytes, written as 32 hex characters
)

// linkCodes holds the pending link codes, in memory only.
// Methods are safe for concurrent use.
type linkCodes struct {
	mu     sync.Mutex
	tokens map[string]string
}

// create returns a new link code that is valid for linkCodeTTL.
func (lc *linkCodes) create() string {
	b := make([]byte, linkCodeSize)
	rand.Read(b)
	code := hex.EncodeToString(b)

	lc.mu.Lock()
	defer lc.mu.Unlock()
	if lc.tokens == nil {
		lc.tokens = make(map[string]string)
	}
	lc.tokens[code] = ""
	// The timer is the only expiry:
	// a code is valid for as long as it is in the map.
	time.AfterFunc(linkCodeTTL, func() { lc.forget(code) })
	return code
}

// pending reports whether the code is waiting for its login.
func (lc *linkCodes) pending(code string) bool {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	token, ok := lc.tokens[code]
	return ok && token == ""
}

// bind stores the token of the login made with the code.
// It reports false unless the code is waiting for its login: each code takes one.
func (lc *linkCodes) bind(code, token string) bool {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	if bound, ok := lc.tokens[code]; !ok || bound != "" {
		return false
	}
	lc.tokens[code] = token
	return true
}

// take returns the token bound to the code and forgets the code, so a token is handed out once.
// Until a token is bound it reports false and keeps the code.
func (lc *linkCodes) take(code string) (token string, ok bool) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	token = lc.tokens[code]
	if token == "" {
		return "", false
	}
	delete(lc.tokens, code)
	return token, true
}

// forget removes the code and its token.
func (lc *linkCodes) forget(code string) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	delete(lc.tokens, code)
}
