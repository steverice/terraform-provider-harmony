package harmony

import "testing"

func TestSoapEnvelope(t *testing.T) {
	got := soapEnvelope(`<Ping xmlns="http://tempuri.org/"/>`)
	want := `<?xml version="1.0" encoding="utf-8"?>` +
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<Ping xmlns="http://tempuri.org/"/>` +
		`</s:Body></s:Envelope>`
	if got != want {
		t.Errorf("envelope mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestSoapFault(t *testing.T) {
	body := []byte(`<s:Envelope><s:Body><s:Fault>` +
		`<faultstring xml:lang="en-US">Access is denied.</faultstring>` +
		`</s:Fault></s:Body></s:Envelope>`)
	if got := soapFault(body); got != "Access is denied." {
		t.Errorf("soapFault = %q, want %q", got, "Access is denied.")
	}
}

// TestGatedCallsRefuse verifies the safety gate: with AllowLive=false (the default), no
// networked method may proceed. This is the guard that keeps plan/apply off a precious hub.
func TestGatedCallsRefuse(t *testing.T) {
	c := NewClient(Config{AllowLive: false})

	if err := c.Login(); err != ErrLiveGated {
		t.Errorf("Login(): got %v, want ErrLiveGated", err)
	}
	if _, err := c.soapCall(EndpointRemoteManager, ActionGetSyncStatus, "<x/>"); err != ErrLiveGated {
		t.Errorf("soapCall(): got %v, want ErrLiveGated", err)
	}
	if _, err := c.GetButtonMaps("123"); err != ErrLiveGated {
		t.Errorf("GetButtonMaps(): got %v, want ErrLiveGated", err)
	}
}
