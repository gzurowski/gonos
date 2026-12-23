package server

import (
	"encoding/xml"
	"testing"
	"time"
)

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
