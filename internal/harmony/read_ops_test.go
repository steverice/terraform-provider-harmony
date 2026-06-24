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

// TestParseButtonMaps drives the parser off a sanitized GetButtonMaps response (real structure
// validated live): a DeviceButtonMap keyed by ButtonMapIdentifier + the Id{Value} DeviceId, and
// a button (FunctionGroupType + ButtonKey) whose primary ButtonAction is a ButtonCommandAction.
func TestParseButtonMaps(t *testing.T) {
	c := `http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data`
	id := func(v string) string {
		return `<a:DeviceId xmlns:b="` + c + `"><b:Value>` + v + `</b:Value></a:DeviceId>`
	}
	resp := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<GetButtonMapsResponse xmlns="http://tempuri.org/">` +
		`<GetButtonMapsResult xmlns:a="` + DCUserButtonMapping + `" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">` +
		`<a:AbstractButtonMap i:type="a:DeviceButtonMap">` +
		`<a:ButtonMapIdentifier>device_46091040</a:ButtonMapIdentifier>` + id("46091040") +
		`<a:Buttons>` +
		`<a:AbstractRemoteButton i:type="a:HardRemoteButton">` +
		`<a:FunctionGroupType>Default</a:FunctionGroupType><a:ButtonKey>Menu</a:ButtonKey>` +
		`<a:ButtonAction i:type="a:ButtonCommandAction"><a:CommandName>Menu</a:CommandName>` + id("46091040") + `</a:ButtonAction>` +
		`</a:AbstractRemoteButton>` +
		`</a:Buttons></a:AbstractButtonMap>` +
		`</GetButtonMapsResult></GetButtonMapsResponse></s:Body></s:Envelope>`

	maps, err := parseButtonMaps([]byte(resp))
	if err != nil {
		t.Fatalf("parseButtonMaps: %v", err)
	}
	if len(maps) != 1 {
		t.Fatalf("got %d maps, want 1", len(maps))
	}
	m := maps[0]
	if m.ID != "device_46091040" || m.DeviceID != "46091040" {
		t.Errorf("map = {ID:%q DeviceID:%q}, want {device_46091040 46091040}", m.ID, m.DeviceID)
	}
	if len(m.Buttons) != 1 {
		t.Fatalf("got %d buttons, want 1", len(m.Buttons))
	}
	b := m.Buttons[0]
	if b.Group != "Default" || b.Name != "Menu" {
		t.Errorf("button = {Group:%q Name:%q}, want {Default Menu}", b.Group, b.Name)
	}
	if b.Action.Type != "ButtonCommandAction" || b.Action.DeviceID != "46091040" || b.Action.Command != "Menu" {
		t.Errorf("action = %+v, want {ButtonCommandAction 46091040 Menu}", b.Action)
	}
}

// TestParseButtonMapsUserOverride asserts the persisted ButtonMapId of a user override is captured
// (distinct from ButtonMapIdentifier, which goes nil on a saved override). The Delete path needs it
// to restore the map to default.
func TestParseButtonMapsUserOverride(t *testing.T) {
	c := `http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data`
	resp := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<GetButtonMapsResponse xmlns="http://tempuri.org/">` +
		`<GetButtonMapsResult xmlns:a="` + DCUserButtonMapping + `" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">` +
		`<a:AbstractButtonMap i:type="a:DeviceButtonMap">` +
		`<a:ButtonMapId xmlns:b="` + c + `"><b:IsPersisted>true</b:IsPersisted><b:Value>52907867</b:Value></a:ButtonMapId>` +
		`<a:ButtonMapIdentifier i:nil="true"/>` +
		`<a:DeviceId xmlns:b="` + c + `"><b:Value>46091044</b:Value></a:DeviceId>` +
		`</a:AbstractButtonMap>` +
		`</GetButtonMapsResult></GetButtonMapsResponse></s:Body></s:Envelope>`

	maps, err := parseButtonMaps([]byte(resp))
	if err != nil {
		t.Fatalf("parseButtonMaps: %v", err)
	}
	if len(maps) != 1 {
		t.Fatalf("got %d maps, want 1", len(maps))
	}
	if maps[0].ButtonMapID != "52907867" {
		t.Errorf("ButtonMapID = %q, want 52907867", maps[0].ButtonMapID)
	}
	if maps[0].ID != "" {
		t.Errorf("ButtonMapIdentifier should be empty on an override, got %q", maps[0].ID)
	}
}

// TestParseDevices drives the parser off a sanitized GetDevices response (real structure
// validated live, synthetic ids): the Id{Value} wrapper + Manufacturer/Model.
func TestParseDevices(t *testing.T) {
	c := `http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data`
	dev := func(id, mfr, model string) string {
		return `<a:Device><a:Id xmlns:b="` + c + `"><b:Value>` + id + `</b:Value></a:Id>` +
			`<a:Manufacturer>` + mfr + `</a:Manufacturer><a:Model>` + model + `</a:Model></a:Device>`
	}
	resp := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<GetDevicesResponse xmlns="http://tempuri.org/">` +
		`<GetDevicesResult xmlns:a="` + DCDevice + `">` +
		dev("46091043", "Denon", "AVR-X2800H") + dev("46091044", "LG", "OLED") +
		`</GetDevicesResult></GetDevicesResponse></s:Body></s:Envelope>`

	devs, err := parseDevices([]byte(resp))
	if err != nil {
		t.Fatalf("parseDevices: %v", err)
	}
	if len(devs) != 2 {
		t.Fatalf("got %d devices, want 2", len(devs))
	}
	if devs[0].ID != "46091043" || devs[0].Manufacturer != "Denon" || devs[0].Model != "AVR-X2800H" {
		t.Errorf("device[0] = %+v, want {46091043 Denon AVR-X2800H}", devs[0])
	}
}

// TestParseActivities drives the parser off a sanitized SimpleGetActivities response (the real
// structure validated live, synthetic ids): the Id{Value} wrapper, ActivityOrder, and a
// polymorphic role with its xsi:type discriminator + SelectedInput.
func TestParseActivities(t *testing.T) {
	c := `http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data`
	id := func(v string) string {
		return `<Id xmlns:c="` + c + `"><c:Value>` + v + `</c:Value></Id>`
	}
	resp := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<SimpleGetActivitiesResponse xmlns="http://tempuri.org/">` +
		`<SimpleGetActivitiesResult xmlns:a="` + DCActivity + `" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">` +
		`<a:Activity>` + id("30278677") + `<a:Name>Watch TV</a:Name><a:ActivityOrder>0</a:ActivityOrder>` +
		`<a:Roles>` +
		`<a:AbstractActivityRole i:type="a:DisplayActivityRole">` +
		`<a:DeviceId xmlns:b="` + c + `"><b:Value>46091043</b:Value></a:DeviceId>` +
		`<a:PowerOnOrder>1</a:PowerOnOrder><a:PowerOffOrder>1</a:PowerOffOrder>` +
		`<a:SelectedInput><a:Id xmlns:b="` + c + `"><b:Value>117337871</b:Value></a:Id><a:Name>HDMI 4</a:Name></a:SelectedInput>` +
		`</a:AbstractActivityRole>` +
		`</a:Roles></a:Activity>` +
		`<a:Activity>` + id("30279416") + `<a:Name>Watch Blu-Ray</a:Name><a:ActivityOrder>1</a:ActivityOrder><a:Roles/></a:Activity>` +
		`</SimpleGetActivitiesResult></SimpleGetActivitiesResponse></s:Body></s:Envelope>`

	acts, err := parseActivities([]byte(resp))
	if err != nil {
		t.Fatalf("parseActivities: %v", err)
	}
	if len(acts) != 2 {
		t.Fatalf("got %d activities, want 2", len(acts))
	}
	if acts[0].ID != "30278677" || acts[0].Name != "Watch TV" || acts[0].Order != 0 {
		t.Errorf("activity[0] = {ID:%q Name:%q Order:%d}, want {30278677 Watch TV 0}", acts[0].ID, acts[0].Name, acts[0].Order)
	}
	if len(acts[0].Roles) != 1 {
		t.Fatalf("activity[0] roles = %d, want 1", len(acts[0].Roles))
	}
	r := acts[0].Roles[0]
	if r.Type != "DisplayActivityRole" || r.DeviceID != "46091043" || r.SelectedInput != "117337871" {
		t.Errorf("role = {Type:%q DeviceID:%q SelectedInput:%q}, want {DisplayActivityRole 46091043 117337871}", r.Type, r.DeviceID, r.SelectedInput)
	}
	if r.PowerOnOrder == nil || *r.PowerOnOrder != 1 {
		t.Errorf("role PowerOnOrder = %v, want 1", r.PowerOnOrder)
	}
	if acts[1].ID != "30279416" || acts[1].Name != "Watch Blu-Ray" || len(acts[1].Roles) != 0 {
		t.Errorf("activity[1] = %+v, want {30279416 Watch Blu-Ray, 0 roles}", acts[1])
	}
}
