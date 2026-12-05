package main

import (
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gzurowski/gonos/internal/smapi"
)

func TestGetAppLink(t *testing.T) {
	tests := []struct {
		name      string
		url       string
		wantLogin string
	}{
		{"no base path", "https://gonos.example.com", "https://gonos.example.com/login"},
		{"base path", "https://gonos.example.com/music", "https://gonos.example.com/music/login"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := newTestServer(t, tt.url)

			// Act
			resp := s.getAppLink()
			got, err := xml.Marshal(resp)

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			want := `<getAppLinkResponse xmlns="http://www.sonos.com/Services/1.1"><getAppLinkResult><authorizeAccount>` +
				`<appUrlStringId>AppLinkMessage</appUrlStringId><deviceLink>` +
				`<regUrl>` + tt.wantLogin + `?linkCode=` + resp.LinkCode + `</regUrl>` +
				`<linkCode>` + resp.LinkCode + `</linkCode><showLinkCode>false</showLinkCode>` +
				`</deviceLink></authorizeAccount></getAppLinkResult></getAppLinkResponse>`
			if string(got) != want {
				t.Errorf("response = %s, want %s", got, want)
			}
			if !s.linkCodes.bind(resp.LinkCode, "token") {
				t.Errorf("link code %q is not waiting for a login", resp.LinkCode)
			}
			if got := s.url.String(); got != tt.url {
				t.Errorf("public URL = %q after the call, want %q", got, tt.url)
			}
		})
	}
}

func TestGetDeviceAuthToken(t *testing.T) {
	// Arrange: bob has logged in with the link code
	s := &server{tokens: newTestTokenSealer(t, 1)}
	code := s.linkCodes.create()
	s.linkCodes.bind(code, storedToken)

	// Act
	resp, err := s.getDeviceAuthToken(code)
	if err != nil {
		t.Fatal(err)
	}
	got, err := xml.Marshal(resp)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<getDeviceAuthTokenResponse xmlns="http://www.sonos.com/Services/1.1"><getDeviceAuthTokenResult>` +
		`<authToken>` + storedToken + `</authToken><privateKey>alwaysReauthenticate</privateKey>` +
		// The hash is the SHA-256 of "bob".
		`<userInfo><userIdHashCode>81b637d8fcd2c6da6359e6963113a1170de795e4b725b84d1e0b4cfd9ec58ce9</userIdHashCode>` +
		`<nickname>bob</nickname></userInfo>` +
		`</getDeviceAuthTokenResult></getDeviceAuthTokenResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetDeviceAuthTokenNotLinked(t *testing.T) {
	// Arrange
	s := &server{tokens: newTestTokenSealer(t, 1)}
	pending := s.linkCodes.create()
	used := s.linkCodes.create()
	s.linkCodes.bind(used, storedToken)
	if _, err := s.getDeviceAuthToken(used); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		code string
	}{
		{"no login yet", pending},
		{"token already handed out", used},
		{"unknown code", "abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := s.getDeviceAuthToken(tt.code)

			// Assert
			if !errors.Is(err, smapi.ErrNotLinked) {
				t.Errorf("err = %v, want %v", err, smapi.ErrNotLinked)
			}
		})
	}
}

func TestGetDeviceAuthTokenBadToken(t *testing.T) {
	// Arrange
	s := &server{tokens: newTestTokenSealer(t, 1)}
	code := s.linkCodes.create()
	s.linkCodes.bind(code, "not a token")

	// Act
	_, err := s.getDeviceAuthToken(code)

	// Assert
	if err == nil {
		t.Fatal("no error, want one")
	}
	if _, ok := errors.AsType[*smapi.Fault](err); ok {
		t.Errorf("err = %v is a fault, want an error that Sonos does not see", err)
	}
}

func TestNickname(t *testing.T) {
	tests := []struct {
		name string
		user string
		want string
	}{
		{"short", "bob", "bob"},
		{"at the limit", strings.Repeat("a", 32), strings.Repeat("a", 32)},
		{"too long", strings.Repeat("a", 33), strings.Repeat("a", 32)},
		// The limit counts characters, and an é takes two bytes.
		{"too long, two bytes per character", strings.Repeat("é", 33), strings.Repeat("é", 32)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := nickname(tt.user)

			// Assert
			if got != tt.want {
				t.Errorf("nickname = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetLastUpdate(t *testing.T) {
	// Arrange
	s := &server{started: time.Unix(1000, 0)}

	// Act
	got, err := xml.Marshal(s.getLastUpdate(time.Unix(2000, 0)))

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<getLastUpdateResponse xmlns="http://www.sonos.com/Services/1.1"><getLastUpdateResult>` +
		`<catalog>1000</catalog><favorites>2000</favorites>` +
		`<pollInterval>60</pollInterval><autoRefreshEnabled>true</autoRefreshEnabled>` +
		`</getLastUpdateResult></getLastUpdateResponse>`
	if string(got) != want {
		t.Errorf("response = %s, want %s", got, want)
	}
}

func TestGetMediaURI(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		id      string
		wantURI string
	}{
		{"no base path", "https://gonos.example.com", "track:42", "https://gonos.example.com/stream/42"},
		{"base path", "https://gonos.example.com/music", "track:42", "https://gonos.example.com/music/stream/42"},
		{"ID that a URL must escape", "https://gonos.example.com", "track:a/b?c d", "https://gonos.example.com/stream/a%2Fb%3Fc%20d"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := newTestServer(t, tt.url)

			// Act
			resp, err := s.getMediaURI("the-token", tt.id)
			if err != nil {
				t.Fatal(err)
			}
			got, err := xml.Marshal(resp)

			// Assert: the token is in the header, not in the URL
			if err != nil {
				t.Fatal(err)
			}
			want := `<getMediaURIResponse xmlns="http://www.sonos.com/Services/1.1">` +
				`<getMediaURIResult>` + tt.wantURI + `</getMediaURIResult>` +
				`<httpHeaders><httpHeader><header>authorization</header><value>the-token</value></httpHeader></httpHeaders>` +
				`</getMediaURIResponse>`
			if string(got) != want {
				t.Errorf("response = %s, want %s", got, want)
			}
		})
	}
}

func TestGetMediaURIRejects(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"no ID", ""},
		{"ID without a prefix", "42"},
		{"not a track", "album:42"},
		{"track without an ID", "track:"},
		{"ID that names the folder", "track:."},
		{"ID that names the parent folder", "track:.."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := newTestServer(t, "https://gonos.example.com")

			// Act
			_, err := s.getMediaURI("the-token", tt.id)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}

func TestRateItem(t *testing.T) {
	tests := []struct {
		name     string
		rating   int
		wantPath string // the Subsonic call
	}{
		{"heart selected", 101, "/rest/star"},
		{"heart not selected", 100, "/rest/unstar"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var gotPath, gotID, gotUser string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath, gotID, gotUser = r.URL.Path, r.URL.Query().Get("id"), r.URL.Query().Get("u")
				io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
			}))
			defer srv.Close()
			s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

			// Act
			resp, err := s.rateItem(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "track:tr-7", tt.rating)
			if err != nil {
				t.Fatal(err)
			}
			got, err := xml.Marshal(resp)

			// Assert: Subsonic changes the star of the song in the ID, as the user in the token
			if err != nil {
				t.Fatal(err)
			}
			if gotPath != tt.wantPath {
				t.Errorf("path = %q, want %q", gotPath, tt.wantPath)
			}
			if gotID != "tr-7" {
				t.Errorf("song ID = %q, want %q", gotID, "tr-7")
			}
			if gotUser != "bob" {
				t.Errorf("user = %q, want %q", gotUser, "bob")
			}
			want := `<rateItemResponse xmlns="http://www.sonos.com/Services/1.1">` +
				`<rateItemResult><shouldSkip>false</shouldSkip></rateItemResult></rateItemResponse>`
			if string(got) != want {
				t.Errorf("response = %s, want %s", got, want)
			}
		})
	}
}

func TestRateItemRejectsID(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"no ID", ""},
		{"ID without a prefix", "tr-7"},
		{"not a track", "album:al-1"},
		{"track without an ID", "track:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act: a server without a Subsonic client, so a call would fail the test
			_, err := (&server{}).rateItem(t.Context(), credentials{}, tt.id, 101)

			// Assert
			if !errors.Is(err, smapi.ErrItemNotFound) {
				t.Errorf("err = %v, want %v", err, smapi.ErrItemNotFound)
			}
		})
	}
}

func TestRateItemRejectsRating(t *testing.T) {
	tests := []struct {
		name   string
		rating int
	}{
		{"no rating", 0},
		{"below the two ratings", 99},
		{"above the two ratings", 102},
		{"negative", -101},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act: a server without a Subsonic client, so a call would fail the test
			_, err := (&server{}).rateItem(t.Context(), credentials{}, "track:tr-7", tt.rating)

			// Assert: Sonos gets the generic fault, and the log gets the cause
			if _, isFault := errors.AsType[*smapi.Fault](err); err == nil || isFault {
				t.Errorf("err = %v, want an error that is not a fault", err)
			}
		})
	}
}

func TestRateItemSubsonicError(t *testing.T) {
	// Arrange: the password changed after the login
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"subsonic-response":{"status":"failed","version":"1.16.1","error":{"code":40,"message":"Wrong username or password"}}}`)
	}))
	defer srv.Close()
	s := &server{subsonic: newTestSubsonicClient(t, srv.URL)}

	for _, rating := range []int{100, 101} {
		t.Run(strconv.Itoa(rating), func(t *testing.T) {
			// Act
			_, err := s.rateItem(t.Context(), credentials{user: "bob", hash: "abc", salt: "def"}, "track:tr-7", rating)

			// Assert: Sonos learns that the star did not change
			if !errors.Is(err, smapi.ErrLoginUnauthorized) {
				t.Errorf("err = %v, want %v", err, smapi.ErrLoginUnauthorized)
			}
		})
	}
}
