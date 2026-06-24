package harmony

import (
	"bytes"
	"strings"
	"testing"
)

// A two-device GetButtonMaps response — each map keyed by its <DeviceId> (the stable key; the
// ButtonMapIdentifier goes nil once a device map is saved as a user override). Enough to prove
// the surgical edit changes exactly the targeted button and preserves every other byte.
const dcCommonNS = `http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data`

const sampleButtonMapsXML = `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
	`<GetButtonMapsResponse xmlns="http://tempuri.org/"><GetButtonMapsResult xmlns:a="urn:ubm" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">` +
	`<a:AbstractButtonMap i:type="a:DeviceButtonMap"><a:ButtonMapIdentifier>device_111</a:ButtonMapIdentifier>` +
	`<a:Buttons>` +
	`<a:AbstractRemoteButton><a:ButtonAction i:type="a:ButtonCommandAction"><a:CommandName>Menu</a:CommandName><a:Order>0</a:Order></a:ButtonAction><a:ButtonKey>Menu</a:ButtonKey></a:AbstractRemoteButton>` +
	`<a:AbstractRemoteButton><a:ButtonAction i:type="a:ButtonCommandAction"><a:CommandName>Exit</a:CommandName><a:Order>0</a:Order></a:ButtonAction><a:ButtonKey>Exit</a:ButtonKey></a:AbstractRemoteButton>` +
	`</a:Buttons>` +
	`<a:DeviceId xmlns:b="` + dcCommonNS + `"><b:Value>111</b:Value></a:DeviceId>` +
	`</a:AbstractButtonMap>` +
	`<a:AbstractButtonMap i:type="a:DeviceButtonMap"><a:ButtonMapIdentifier>device_222</a:ButtonMapIdentifier>` +
	`<a:Buttons>` +
	`<a:AbstractRemoteButton><a:ButtonAction i:type="a:ButtonCommandAction"><a:CommandName>Menu</a:CommandName></a:ButtonAction><a:ButtonKey>Menu</a:ButtonKey></a:AbstractRemoteButton>` +
	`</a:Buttons>` +
	`<a:DeviceId xmlns:b="` + dcCommonNS + `"><b:Value>222</b:Value></a:DeviceId>` +
	`</a:AbstractButtonMap>` +
	`</GetButtonMapsResult></GetButtonMapsResponse></s:Body></s:Envelope>`

func TestExtractButtonMap(t *testing.T) {
	inner, itype, err := extractButtonMap([]byte(sampleButtonMapsXML), "111")
	if err != nil {
		t.Fatalf("extractButtonMap: %v", err)
	}
	if itype != "a:DeviceButtonMap" {
		t.Errorf("itype = %q, want a:DeviceButtonMap", itype)
	}
	s := string(inner)
	// inner = device 111's content only (not device_222, not the AbstractButtonMap tags).
	if !strings.Contains(s, "device_111") || strings.Contains(s, "device_222") {
		t.Errorf("inner content wrong (should be device 111 only):\n%s", s)
	}
	if strings.Contains(s, "<a:AbstractButtonMap") || strings.Contains(s, "</a:AbstractButtonMap>") {
		t.Errorf("inner should exclude the AbstractButtonMap tags themselves")
	}
	if !strings.Contains(s, "<a:ButtonKey>Menu</a:ButtonKey>") || !strings.Contains(s, "<a:ButtonKey>Exit</a:ButtonKey>") {
		t.Errorf("inner missing the map's buttons:\n%s", s)
	}
	if _, _, err := extractButtonMap([]byte(sampleButtonMapsXML), "999"); err == nil {
		t.Error("expected error for a device that does not exist")
	}
}

func TestEditCommandInMap(t *testing.T) {
	inner, _, err := extractButtonMap([]byte(sampleButtonMapsXML), "111")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	out, err := editCommandInMap(inner, "Exit", "Clear")
	if err != nil {
		t.Fatalf("editCommandInMap: %v", err)
	}
	// 1. The targeted button's command changed.
	if !strings.Contains(string(out), `<a:CommandName>Clear</a:CommandName><a:Order>0</a:Order></a:ButtonAction><a:ButtonKey>Exit`) {
		t.Errorf("Exit command not changed to Clear:\n%s", out)
	}
	// 2. Nothing else changed: reversing the single edit reproduces the input exactly.
	if got := bytes.Replace(out, []byte(">Clear<"), []byte(">Exit<"), 1); !bytes.Equal(got, inner) {
		t.Errorf("edit changed more than the target command")
	}
	// 3. The map's Menu command is untouched.
	if bytes.Count(out, []byte(`<a:CommandName>Menu</a:CommandName>`)) != 1 {
		t.Errorf("the Menu command was altered")
	}
}

func TestEditCommandInMapErrors(t *testing.T) {
	inner, _, _ := extractButtonMap([]byte(sampleButtonMapsXML), "111")
	if _, err := editCommandInMap(inner, "Nope", "X"); err == nil {
		t.Error("expected error for a button key that does not exist")
	}
}

func TestEditCommandInMapEscapes(t *testing.T) {
	inner, _, _ := extractButtonMap([]byte(sampleButtonMapsXML), "111")
	out, err := editCommandInMap(inner, "Exit", "A&B<C")
	if err != nil {
		t.Fatalf("editCommandInMap: %v", err)
	}
	if !strings.Contains(string(out), `<a:CommandName>A&amp;B&lt;C</a:CommandName>`) {
		t.Errorf("new command not XML-escaped:\n%s", out)
	}
}
