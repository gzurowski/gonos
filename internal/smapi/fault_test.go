package smapi_test

import (
	"encoding/xml"
	"testing"

	"github.com/gzurowski/gonos/internal/smapi"
)

func TestNotLinkedFault(t *testing.T) {
	// Act
	got, err := xml.Marshal(smapi.ErrNotLinked)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	want := `<soap:Fault><faultcode>Client.NOT_LINKED_RETRY</faultcode>` +
		`<faultstring>No login with this link code yet.</faultstring><detail>` +
		`<SonosError xmlns="http://www.sonos.com/Services/1.1">5</SonosError>` +
		`<ExceptionInfo xmlns="http://www.sonos.com/Services/1.1">NOT_LINKED_RETRY</ExceptionInfo>` +
		`</detail></soap:Fault>`
	if string(got) != want {
		t.Errorf("fault = %s, want %s", got, want)
	}
}
