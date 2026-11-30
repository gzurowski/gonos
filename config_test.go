package main

import (
	"log/slog"
	"strings"
	"testing"
)

func validEnv() map[string]string {
	return map[string]string{
		"GONOS_URL":          "https://gonos.example.com/music/",
		"GONOS_SUBSONIC_URL": "http://navidrome:4533",
		"GONOS_SECRET":       strings.Repeat("0f", secretSize),
	}
}

func lookup(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestLoadConfig(t *testing.T) {
	// Arrange
	vars := validEnv()

	// Act
	cfg, err := loadConfig(lookup(vars))

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cfg.url.String(), "https://gonos.example.com/music"; got != want {
		t.Errorf("url = %q, want %q", got, want)
	}
	if got, want := cfg.subsonicURL.String(), "http://navidrome:4533"; got != want {
		t.Errorf("subsonicURL = %q, want %q", got, want)
	}
	if len(cfg.secret) != secretSize {
		t.Errorf("secret has %d bytes, want %d", len(cfg.secret), secretSize)
	}
	if cfg.addr != defaultAddr {
		t.Errorf("addr = %q, want %q", cfg.addr, defaultAddr)
	}
	if cfg.logLevel != slog.LevelInfo {
		t.Errorf("logLevel = %v, want %v", cfg.logLevel, slog.LevelInfo)
	}
}

func TestLoadConfigOptionalSettings(t *testing.T) {
	// Arrange
	vars := validEnv()
	vars["GONOS_ADDR"] = "127.0.0.1:9000"
	vars["GONOS_LOG_LEVEL"] = "debug"

	// Act
	cfg, err := loadConfig(lookup(vars))

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if cfg.addr != "127.0.0.1:9000" {
		t.Errorf("addr = %q, want %q", cfg.addr, "127.0.0.1:9000")
	}
	if cfg.logLevel != slog.LevelDebug {
		t.Errorf("logLevel = %v, want %v", cfg.logLevel, slog.LevelDebug)
	}
}

func TestLoadConfigRejects(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{"missing url", "GONOS_URL", ""},
		{"plain http url", "GONOS_URL", "http://gonos.example.com"},
		{"url without host", "GONOS_URL", "https:///music"},
		{"url with space in path", "GONOS_URL", "https://gonos.example.com/my%20music"},
		{"url with wildcard in path", "GONOS_URL", "https://gonos.example.com/{id}"},
		{"url with empty path segment", "GONOS_URL", "https://gonos.example.com/a//b"},
		{"url with query", "GONOS_URL", "https://gonos.example.com/music?x=1"},
		{"url with empty query", "GONOS_URL", "https://gonos.example.com/music?"},
		{"url with fragment", "GONOS_URL", "https://gonos.example.com/music#top"},
		{"ftp subsonic url", "GONOS_SUBSONIC_URL", "ftp://navidrome"},
		{"subsonic url with password", "GONOS_SUBSONIC_URL", "http://admin:hunter2@navidrome:4533"},
		{"short secret", "GONOS_SECRET", strings.Repeat("0f", secretSize-1)},
		{"non-hex secret", "GONOS_SECRET", strings.Repeat("xy", secretSize)},
		{"unknown log level", "GONOS_LOG_LEVEL", "loud"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			vars := validEnv()
			vars[tt.key] = tt.value

			// Act
			_, err := loadConfig(lookup(vars))

			// Assert
			if err == nil || !strings.Contains(err.Error(), tt.key) {
				t.Errorf("error = %v, want one that names %s", err, tt.key)
			}
		})
	}
}

func TestLoadConfigKeepsSecretOutOfErrors(t *testing.T) {
	for _, secret := range []string{"wrong-length", strings.Repeat("xy", secretSize)} {
		// Arrange
		vars := validEnv()
		vars["GONOS_SECRET"] = secret

		// Act
		_, err := loadConfig(lookup(vars))

		// Assert
		if err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("error = %v, want one that does not contain the secret", err)
		}
	}
}

func TestLoadConfigKeepsPasswordOutOfErrors(t *testing.T) {
	urls := []string{
		"http://admin:hunter2@navidrome:4533",
		"admin:hunter2@navidrome:4533",        // no scheme
		"http://admin:hunter2@navidrome:port", // does not parse
	}
	for _, u := range urls {
		// Arrange
		vars := validEnv()
		vars["GONOS_SUBSONIC_URL"] = u

		// Act
		_, err := loadConfig(lookup(vars))

		// Assert
		if err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("error = %v, want one that does not contain the password", err)
		}
	}
}
