package main

import (
	"cmp"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	defaultAddr = ":4554"
	secretSize  = 32 // bytes
)

// The base path becomes a ServeMux pattern and part of every URL sent to Sonos,
// so only characters without a special meaning in either are allowed.
var validBasePath = regexp.MustCompile(`^(/[A-Za-z0-9_-]+)*$`)

// config holds the settings from the environment.
type config struct {
	// public address of gonos, without a trailing slash
	url         *url.URL
	subsonicURL *url.URL
	secret      []byte
	addr        string
	logLevel    slog.Level
}

// loadConfig loads the configuration from the environment using getenv.
func loadConfig(getenv func(string) string) (config, error) {
	// Sonos only supports https for callbacks:
	publicURL, err := parseURL(getenv("GONOS_URL"), "https")
	if err != nil {
		return config{}, fmt.Errorf("GONOS_URL: %w", err)
	}
	if p := publicURL.EscapedPath(); !validBasePath.MatchString(p) {
		return config{}, fmt.Errorf("GONOS_URL: path %q may only contain letters, digits, - and _", p)
	}
	subsonicURL, err := parseURL(getenv("GONOS_SUBSONIC_URL"), "http", "https")
	if err != nil {
		return config{}, fmt.Errorf("GONOS_SUBSONIC_URL: %w", err)
	}
	secret, err := parseSecret(getenv("GONOS_SECRET"))
	if err != nil {
		return config{}, fmt.Errorf("GONOS_SECRET: %w", err)
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(cmp.Or(getenv("GONOS_LOG_LEVEL"), "info"))); err != nil {
		return config{}, fmt.Errorf("GONOS_LOG_LEVEL: %w", err)
	}

	return config{
		url:         publicURL,
		subsonicURL: subsonicURL,
		secret:      secret,
		addr:        cmp.Or(getenv("GONOS_ADDR"), defaultAddr),
		logLevel:    level,
	}, nil
}

// parseURL avoids putting the value into an error message: it may contain a password.
func parseURL(s string, schemes ...string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSuffix(s, "/"))
	if err != nil {
		// err quotes the whole value, so it is not passed on.
		return nil, errors.New("want a valid URL")
	}
	if !slices.Contains(schemes, u.Scheme) || u.Host == "" {
		return nil, fmt.Errorf("want an absolute %s URL", strings.Join(schemes, " or "))
	}
	if u.User != nil {
		return nil, errors.New("want a URL without user name and password")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("want a URL without query and fragment")
	}
	return u, nil
}

// parseSecret avoids putting the secret value into an error message.
func parseSecret(s string) ([]byte, error) {
	if want := hex.EncodedLen(secretSize); len(s) != want {
		return nil, fmt.Errorf("want %d hex characters, got %d; generate one with `openssl rand -hex %d`", want, len(s), secretSize)
	}
	secret, err := hex.DecodeString(s)
	if err != nil {
		return nil, errors.New("want hex characters only (0-9, a-f)")
	}
	return secret, nil
}
