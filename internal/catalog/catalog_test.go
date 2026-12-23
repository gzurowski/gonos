package catalog

import (
	"errors"
	"net/url"
	"testing"

	"github.com/gzurowski/gonos/internal/subsonic"
)

func newTestCatalog(t *testing.T, rawURL string) *Catalog {
	t.Helper()
	base, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	creds := subsonic.Credentials{User: "bob", Hash: "abc", Salt: "def"}
	return New(subsonic.NewClient(base), creds, testArtURI)
}

func testArtURI(creds subsonic.Credentials, id string) string {
	if id == "" {
		return ""
	}
	return "https://art.example.com/" + creds.User + "/" + id
}

func assertSubsonicError(t *testing.T, err error, wantCode int) {
	t.Helper()
	if e, ok := errors.AsType[*subsonic.Error](err); !ok || e.Code != wantCode {
		t.Errorf("error = %v, want Subsonic error code %d", err, wantCode)
	}
}
