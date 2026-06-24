package harmony

import (
	"bytes"
	"strings"
	"testing"
)

// A two-device, two-button GetButtonMaps response — enough to prove the surgical edit changes
// exactly the targeted button's command and preserves every other byte (the fidelity guarantee
// that makes a write safe on an un-rebuildable config).
const sampleButtonMapsXML = `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
	`<GetButtonMapsResponse xmlns="http://tempuri.org/"><GetButtonMapsResult xmlns:a="urn:ubm" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">` +
	`<a:AbstractButtonMap i:type="a:DeviceButtonMap"><a:ButtonMapIdentifier>device_111</a:ButtonMapIdentifier>` +
	`<a:Buttons>` +
	`<a:AbstractRemoteButton><a:ButtonAction i:type="a:ButtonCommandAction"><a:CommandName>Menu</a:CommandName><a:Order>0</a:Order></a:ButtonAction><a:ButtonKey>Menu</a:ButtonKey></a:AbstractRemoteButton>` +
	`<a:AbstractRemoteButton><a:ButtonAction i:type="a:ButtonCommandAction"><a:CommandName>Exit</a:CommandName><a:Order>0</a:Order></a:ButtonAction><a:ButtonKey>Exit</a:ButtonKey></a:AbstractRemoteButton>` +
	`</a:Buttons></a:AbstractButtonMap>` +
	`<a:AbstractButtonMap i:type="a:DeviceButtonMap"><a:ButtonMapIdentifier>device_222</a:ButtonMapIdentifier>` +
	`<a:Buttons>` +
	`<a:AbstractRemoteButton><a:ButtonAction i:type="a:ButtonCommandAction"><a:CommandName>Menu</a:CommandName></a:ButtonAction><a:ButtonKey>Menu</a:ButtonKey></a:AbstractRemoteButton>` +
	`</a:Buttons></a:AbstractButtonMap>` +
	`</GetButtonMapsResult></GetButtonMapsResponse></s:Body></s:Envelope>`

func TestEditButtonCommand(t *testing.T) {
	raw := []byte(sampleButtonMapsXML)
	out, err := editButtonCommand(raw, "device_111", "Exit", "Clear")
	if err != nil {
		t.Fatalf("editButtonCommand: %v", err)
	}

	// 1. The targeted button's command changed.
	if !strings.Contains(string(out), `<a:CommandName>Clear</a:CommandName><a:Order>0</a:Order></a:ButtonAction><a:ButtonKey>Exit`) {
		t.Errorf("Exit button command not changed to Clear:\n%s", out)
	}
	// 2. Nothing else changed: the only byte difference is Exit->Clear. Reconstruct the original
	//    by reversing the edit and compare to the input.
	if got := bytes.Replace(out, []byte(">Clear<"), []byte(">Exit<"), 1); !bytes.Equal(got, raw) {
		t.Errorf("edit changed more than the target command; un-edited copy != original")
	}
	// 3. The other map's identical "Menu" command (device_111 and device_222) is untouched.
	if bytes.Count(out, []byte(`<a:CommandName>Menu</a:CommandName>`)) != 2 {
		t.Errorf("a same-named command elsewhere was altered; want 2 Menu commands intact")
	}
}

func TestEditButtonCommandErrors(t *testing.T) {
	raw := []byte(sampleButtonMapsXML)
	if _, err := editButtonCommand(raw, "device_111", "Nope", "X"); err == nil {
		t.Error("expected error for a button key that does not exist")
	}
	if _, err := editButtonCommand(raw, "device_999", "Exit", "X"); err == nil {
		t.Error("expected error for a device map that does not exist")
	}
}

func TestExtractButtonMap(t *testing.T) {
	inner, itype, err := extractButtonMap([]byte(sampleButtonMapsXML), "device_111")
	if err != nil {
		t.Fatalf("extractButtonMap: %v", err)
	}
	if itype != "a:DeviceButtonMap" {
		t.Errorf("itype = %q, want a:DeviceButtonMap", itype)
	}
	s := string(inner)
	// inner = the device_111 map's content only (not device_222, not the open/close tags).
	if !strings.Contains(s, "device_111") || strings.Contains(s, "device_222") {
		t.Errorf("inner content wrong (should be device_111 only):\n%s", s)
	}
	if strings.Contains(s, "<a:AbstractButtonMap") || strings.Contains(s, "</a:AbstractButtonMap>") {
		t.Errorf("inner should exclude the AbstractButtonMap tags themselves")
	}
	// the content is verbatim — both this map's buttons are present.
	if !strings.Contains(s, "<a:ButtonKey>Menu</a:ButtonKey>") || !strings.Contains(s, "<a:ButtonKey>Exit</a:ButtonKey>") {
		t.Errorf("inner missing the map's buttons:\n%s", s)
	}
}

func TestEditButtonCommandEscapes(t *testing.T) {
	out, err := editButtonCommand([]byte(sampleButtonMapsXML), "device_111", "Exit", "A&B<C")
	if err != nil {
		t.Fatalf("editButtonCommand: %v", err)
	}
	if !strings.Contains(string(out), `<a:CommandName>A&amp;B&lt;C</a:CommandName>`) {
		t.Errorf("new command not XML-escaped:\n%s", out)
	}
}
