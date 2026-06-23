package harmony

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serveSOAP starts an httptest server that returns body for any request and records the last
// SOAPAction + request body seen. The client is pointed at it via BaseURL, so AllowLive is
// safe — it never reaches the live service.
func serveSOAP(t *testing.T, responseBody string) (*httptest.Server, *string, *string) {
	t.Helper()
	var gotAction, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAction = strings.Trim(r.Header.Get("SOAPAction"), `"`)
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		io.WriteString(w, responseBody)
	}))
	t.Cleanup(srv.Close)
	return srv, &gotAction, &gotBody
}

func TestGetButtonMaps(t *testing.T) {
	xsi := `http://www.w3.org/2001/XMLSchema-instance`
	resp := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<GetButtonMapsResponse xmlns="http://tempuri.org/">` +
		`<GetButtonMapsResult xmlns:a="` + DCUserButtonMapping + `" xmlns:i="` + xsi + `">` +
		`<a:AbstractButtonMap i:type="a:ActivityButtonMap">` +
		`<a:Id>BM-1</a:Id><a:ActivityId>50937027</a:ActivityId><a:SurfaceId>SURF-1</a:SurfaceId>` +
		`<a:Buttons>` +
		`<a:AbstractRemoteButton><a:FunctionGroup>ColoredButtons</a:FunctionGroup><a:Name>Red</a:Name>` +
		`<a:Action i:type="a:ButtonCommandAction"><a:DeviceId>81085017</a:DeviceId><a:Command>Direct</a:Command></a:Action>` +
		`</a:AbstractRemoteButton>` +
		`</a:Buttons></a:AbstractButtonMap>` +
		`</GetButtonMapsResult></GetButtonMapsResponse></s:Body></s:Envelope>`

	srv, gotAction, gotBody := serveSOAP(t, resp)
	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, RemoteID: "REMOTE-1"})

	maps, err := c.GetButtonMaps("50937027")
	if err != nil {
		t.Fatalf("GetButtonMaps: %v", err)
	}
	if *gotAction != ActionGetButtonMaps {
		t.Errorf("SOAPAction = %q, want %q", *gotAction, ActionGetButtonMaps)
	}
	if !strings.Contains(*gotBody, "50937027") {
		t.Errorf("request body missing activity id filter:\n%s", *gotBody)
	}
	if len(maps) != 1 {
		t.Fatalf("got %d button maps, want 1", len(maps))
	}
	m := maps[0]
	if m.ID != "BM-1" || m.ActivityID != "50937027" || m.SurfaceID != "SURF-1" {
		t.Errorf("map = {ID:%q ActivityID:%q SurfaceID:%q}, want {BM-1 50937027 SURF-1}", m.ID, m.ActivityID, m.SurfaceID)
	}
	if len(m.Buttons) != 1 {
		t.Fatalf("got %d buttons, want 1", len(m.Buttons))
	}
	b := m.Buttons[0]
	if b.Group != "ColoredButtons" || b.Name != "Red" {
		t.Errorf("button = {Group:%q Name:%q}, want {ColoredButtons Red}", b.Group, b.Name)
	}
	if b.Action.Type != "ButtonCommandAction" || b.Action.DeviceID != "81085017" || b.Action.Command != "Direct" {
		t.Errorf("action = %+v, want {ButtonCommandAction 81085017 Direct}", b.Action)
	}
}

func TestGetMyDevices(t *testing.T) {
	resp := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<GetMyDevicesResponse xmlns="http://tempuri.org/">` +
		`<GetMyDevicesResult xmlns:a="` + DCDevice + `">` +
		`<a:Device><a:Id>81085017</a:Id><a:Manufacturer>Denon</a:Manufacturer><a:Model>AVR-X2800H</a:Model></a:Device>` +
		`<a:Device><a:Id>66589656</a:Id><a:Manufacturer>LG</a:Manufacturer><a:Model>OLED</a:Model></a:Device>` +
		`</GetMyDevicesResult></GetMyDevicesResponse></s:Body></s:Envelope>`

	srv, gotAction, _ := serveSOAP(t, resp)
	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, RemoteID: "REMOTE-1"})

	devs, err := c.GetMyDevices()
	if err != nil {
		t.Fatalf("GetMyDevices: %v", err)
	}
	if *gotAction != ActionGetMyDevices {
		t.Errorf("SOAPAction = %q, want %q", *gotAction, ActionGetMyDevices)
	}
	if len(devs) != 2 {
		t.Fatalf("got %d devices, want 2", len(devs))
	}
	if devs[0].ID != "81085017" || devs[0].Manufacturer != "Denon" || devs[0].Model != "AVR-X2800H" {
		t.Errorf("device[0] = %+v, want {81085017 Denon AVR-X2800H}", devs[0])
	}
}

func TestGetActivities(t *testing.T) {
	resp := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<GetActivitiesResponse xmlns="http://tempuri.org/">` +
		`<GetActivitiesResult xmlns:a="` + DCActivity + `">` +
		`<a:Activity><a:Id>50937027</a:Id><a:Name>Watch TV/Movies</a:Name><a:ActivityOrder>1</a:ActivityOrder></a:Activity>` +
		`<a:Activity><a:Id>52628470</a:Id><a:Name>AUX</a:Name><a:ActivityOrder>3</a:ActivityOrder></a:Activity>` +
		`</GetActivitiesResult></GetActivitiesResponse></s:Body></s:Envelope>`

	srv, gotAction, _ := serveSOAP(t, resp)
	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, RemoteID: "REMOTE-1"})

	acts, err := c.GetActivities()
	if err != nil {
		t.Fatalf("GetActivities: %v", err)
	}
	if *gotAction != ActionGetActivities {
		t.Errorf("SOAPAction = %q, want %q", *gotAction, ActionGetActivities)
	}
	if len(acts) != 2 {
		t.Fatalf("got %d activities, want 2", len(acts))
	}
	if acts[0].ID != "50937027" || acts[0].Name != "Watch TV/Movies" || acts[0].Order != 1 {
		t.Errorf("activity[0] = %+v, want {50937027 Watch TV/Movies 1}", acts[0])
	}
	if acts[1].ID != "52628470" || acts[1].Name != "AUX" || acts[1].Order != 3 {
		t.Errorf("activity[1] = %+v, want {52628470 AUX 3}", acts[1])
	}
}
