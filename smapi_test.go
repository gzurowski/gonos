package main

import (
	"encoding/xml"
	"testing"
	"time"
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
