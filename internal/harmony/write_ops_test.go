package harmony

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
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

// TestEditButtonAction covers cross-device retarget: changing the primary ButtonAction's target
// DeviceId AND CommandName, leaving the FunctionId, double/long-press actions, and every other byte
// untouched. The button has a populated ButtonAction DeviceId (the retarget surface).
func TestEditButtonAction(t *testing.T) {
	inner := []byte(`<a:ButtonMapIdentifier>device_111</a:ButtonMapIdentifier><a:Buttons>` +
		`<a:AbstractRemoteButton><a:ButtonAction i:type="a:ButtonCommandAction">` +
		`<a:CommandName>Direct</a:CommandName>` +
		`<a:DeviceId xmlns:b="` + dcCommonNS + `"><b:IsPersisted>true</b:IsPersisted><b:Value i:type="c:long">111</b:Value></a:DeviceId>` +
		`<a:FunctionId xmlns:b="` + dcCommonNS + `"><b:Value i:type="c:long">90</b:Value></a:FunctionId>` +
		`</a:ButtonAction>` +
		`<a:ButtonLongPressAction i:type="a:ButtonCommandAction"><a:CommandName>Direct</a:CommandName>` +
		`<a:DeviceId xmlns:b="` + dcCommonNS + `"><b:Value i:type="c:long">111</b:Value></a:DeviceId></a:ButtonLongPressAction>` +
		`<a:ButtonKey>Red</a:ButtonKey></a:AbstractRemoteButton>` +
		`</a:Buttons>`)

	out, err := editButtonAction(inner, "Red", "222", "Yellow")
	if err != nil {
		t.Fatalf("editButtonAction: %v", err)
	}
	s := string(out)
	// Primary action: command retargeted, target device retargeted.
	if !strings.Contains(s, `<a:CommandName>Yellow</a:CommandName>`) {
		t.Errorf("primary CommandName not changed to Yellow:\n%s", s)
	}
	if !strings.Contains(s, `<b:Value i:type="c:long">222</b:Value></a:DeviceId>`) {
		t.Errorf("primary ButtonAction DeviceId not changed to 222:\n%s", s)
	}
	// FunctionId untouched; long-press action untouched (still device 111 / Direct).
	if !strings.Contains(s, `<b:Value i:type="c:long">90</b:Value></a:FunctionId>`) {
		t.Errorf("FunctionId was altered:\n%s", s)
	}
	if c := strings.Count(s, `>Direct</a:CommandName>`); c != 1 {
		t.Errorf("long-press CommandName should remain Direct (1 occurrence), got %d:\n%s", c, s)
	}
	if c := strings.Count(s, `>111</b:Value>`); c != 1 {
		t.Errorf("long-press DeviceId should remain 111 (1 occurrence), got %d:\n%s", c, s)
	}
}

// TestEditButtonActionFidelity is the core "writes don't corrupt the precious config" guarantee:
// against a FULL-fidelity button (every field the read DTO drops — EventType/Id/Order, FunctionId,
// ButtonState, ButtonImage, and a populated ButtonLongPressAction with its own command+device), a
// retarget changes ONLY the primary action's CommandName + DeviceId and leaves every other byte
// identical. Verified by reversing exactly the two edits and asserting the original bytes return.
func TestEditButtonActionFidelity(t *testing.T) {
	c := dcCommonNS
	idw := func(v string) string {
		return `<a:DeviceId xmlns:b="` + c + `"><b:IsPersisted>true</b:IsPersisted><b:Value i:type="e:long">` + v + `</b:Value></a:DeviceId>`
	}
	fnId := `<a:FunctionId xmlns:b="` + c + `"><b:IsPersisted>false</b:IsPersisted><b:Value i:type="e:long">90</b:Value></a:FunctionId>`
	inner := []byte(`<a:ButtonMapIdentifier>device_111</a:ButtonMapIdentifier><a:Buttons>` +
		`<a:AbstractRemoteButton i:type="a:HardRemoteButton">` +
		`<a:ButtonAction i:type="a:ButtonCommandAction"><a:EventType>1</a:EventType><a:Id>0</a:Id><a:Order>0</a:Order>` +
		`<a:CommandName>Direct</a:CommandName>` + idw("111") + fnId + `</a:ButtonAction>` +
		`<a:ButtonDoublePressAction i:nil="true"/>` +
		`<a:ButtonId>1876420595</a:ButtonId>` +
		`<a:ButtonLongPressAction i:type="a:ButtonCommandAction"><a:EventType>2</a:EventType><a:Id>0</a:Id><a:Order>0</a:Order>` +
		`<a:CommandName>Return</a:CommandName>` + idw("111") + fnId + `</a:ButtonLongPressAction>` +
		`<a:ButtonState>Original</a:ButtonState>` +
		`<a:ButtonImage>SomeImageKey</a:ButtonImage>` +
		`<a:FunctionGroupType>Default</a:FunctionGroupType>` +
		`<a:ButtonKey>Red</a:ButtonKey>` +
		`</a:AbstractRemoteButton></a:Buttons>`)

	out, err := editButtonAction(inner, "Red", "222", "Yellow")
	if err != nil {
		t.Fatalf("editButtonAction: %v", err)
	}
	// Reverse exactly the two intended edits; the result must be byte-identical to the input.
	rev := out
	rev = bytesReplaceOnce(rev, []byte("<a:CommandName>Yellow</a:CommandName>"), []byte("<a:CommandName>Direct</a:CommandName>"))
	rev = bytesReplaceOnce(rev, []byte(`<b:Value i:type="e:long">222</b:Value>`), []byte(`<b:Value i:type="e:long">111</b:Value>`))
	if !bytes.Equal(rev, inner) {
		t.Errorf("edit changed more than the primary command + device\n got: %s\nwant: %s", out, inner)
	}
	// The long-press action is untouched: its Return command and device 111 survive; only the
	// primary device became 222 (exactly one occurrence).
	if !bytes.Contains(out, []byte("<a:CommandName>Return</a:CommandName>")) {
		t.Errorf("long-press CommandName was altered:\n%s", out)
	}
	if got := bytes.Count(out, []byte(`<b:Value i:type="e:long">222</b:Value>`)); got != 1 {
		t.Errorf("expected exactly 1 retargeted device (222), got %d:\n%s", got, out)
	}
	if got := bytes.Count(out, []byte(`<b:Value i:type="e:long">111</b:Value>`)); got != 1 {
		t.Errorf("expected the long-press device (111) to survive once, got %d:\n%s", got, out)
	}
}

func bytesReplaceOnce(s, old, new []byte) []byte { return bytes.Replace(s, old, new, 1) }

// TestEditButtonActionCommandOnly: a command-only edit (empty newDevice) leaves the DeviceId alone.
func TestEditButtonActionCommandOnly(t *testing.T) {
	inner, _, _ := extractButtonMap([]byte(sampleButtonMapsXML), "111")
	out, err := editButtonAction(inner, "Exit", "", "Clear")
	if err != nil {
		t.Fatalf("editButtonAction: %v", err)
	}
	if !strings.Contains(string(out), `<a:CommandName>Clear</a:CommandName>`) {
		t.Errorf("command not changed:\n%s", out)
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

// TestEditActivityRole covers role retarget: within the activity inner, the DisplayActivityRole's
// target device, selected input, and power orders are spliced, while the sibling role, the role's
// OWN Id (distinct from SelectedInput's Id), and every other byte are preserved.
func TestEditActivityRole(t *testing.T) {
	dc := dcCommonNS
	role := func(itype, dev, roleID, powOff, powOn, inputID, inputName string) string {
		return `<a:AbstractActivityRole i:type="a:` + itype + `">` +
			`<a:DeviceId xmlns:b="` + dc + `"><b:IsPersisted>true</b:IsPersisted><b:Value i:type="c:long">` + dev + `</b:Value></a:DeviceId>` +
			`<a:Id><IsPersisted xmlns="` + dc + `">true</IsPersisted><Value xmlns="` + dc + `">` + roleID + `</Value></a:Id>` +
			`<a:PowerOffOrder>` + powOff + `</a:PowerOffOrder><a:PowerOnOrder>` + powOn + `</a:PowerOnOrder>` +
			`<a:SelectedInput><a:ChannelNumber i:nil="true"/>` +
			`<a:Id><IsPersisted xmlns="` + dc + `">true</IsPersisted><Value xmlns="` + dc + `">` + inputID + `</Value></a:Id>` +
			`<a:Name>` + inputName + `</a:Name></a:SelectedInput>` +
			`</a:AbstractActivityRole>`
	}
	inner := []byte(`<a:Name>Watch TV</a:Name><a:Roles>` +
		role("DisplayActivityRole", "46091043", "166766539", "1", "1", "117337871", "HDMI 4") +
		role("VolumeActivityRole", "50153037", "166766541", "2", "2", "117337872", "HDMI ARC") +
		`</a:Roles>`)

	on, off := 3, 4
	out, err := editActivityRole(inner, RoleEdit{Type: "DisplayActivityRole", Device: "60000000", SelectedInput: "99999999", PowerOnOrder: &on, PowerOffOrder: &off})
	if err != nil {
		t.Fatalf("editActivityRole: %v", err)
	}
	s := string(out)
	// Display role retargeted on all four fields.
	if !strings.Contains(s, `<b:Value i:type="c:long">60000000</b:Value></a:DeviceId>`) {
		t.Errorf("display device not retargeted:\n%s", s)
	}
	if !strings.Contains(s, `>99999999</Value>`) || strings.Contains(s, `>117337871</Value>`) {
		t.Errorf("display selected input not retargeted (want input 99999999, not 117337871):\n%s", s)
	}
	if !strings.Contains(s, `<a:PowerOnOrder>3</a:PowerOnOrder>`) || !strings.Contains(s, `<a:PowerOffOrder>4</a:PowerOffOrder>`) {
		t.Errorf("display power orders not set:\n%s", s)
	}
	// The display role's OWN Id (166766539) is preserved — only SelectedInput's input id changed.
	if !strings.Contains(s, `>166766539</Value>`) {
		t.Errorf("display role's own Id was clobbered:\n%s", s)
	}
	// The Volume role is entirely untouched.
	if !strings.Contains(s, role("VolumeActivityRole", "50153037", "166766541", "2", "2", "117337872", "HDMI ARC")) {
		t.Errorf("Volume role was modified:\n%s", s)
	}
	// Byte-fidelity: reversing exactly the four edits reproduces the input — nothing else moved.
	rev := []byte(s)
	rev = bytesReplaceOnce(rev, []byte(`>60000000</b:Value>`), []byte(`>46091043</b:Value>`))
	rev = bytesReplaceOnce(rev, []byte(`>99999999</Value>`), []byte(`>117337871</Value>`))
	rev = bytesReplaceOnce(rev, []byte(`<a:PowerOnOrder>3</a:PowerOnOrder>`), []byte(`<a:PowerOnOrder>1</a:PowerOnOrder>`))
	rev = bytesReplaceOnce(rev, []byte(`<a:PowerOffOrder>4</a:PowerOffOrder>`), []byte(`<a:PowerOffOrder>1</a:PowerOffOrder>`))
	if !bytes.Equal(rev, inner) {
		t.Errorf("role edit changed more than the four target fields\n got: %s\nwant: %s", s, inner)
	}
}

// TestEditTopLevelFieldFidelity: editing one top-level activity field (Name) changes only that
// field's text — the account id, icon, dates, and the whole Roles subtree are byte-preserved.
func TestEditTopLevelFieldFidelity(t *testing.T) {
	c := dcCommonNS
	inner := []byte(`<a:AccountId xmlns:b="` + c + `"><b:Value i:type="e:long">9850325</b:Value></a:AccountId>` +
		`<a:ActivityOrder>1</a:ActivityOrder><a:DateCreated>2017-12-16T20:15:35.717</a:DateCreated>` +
		`<a:Icon>Default</a:Icon><a:Id xmlns:b="` + c + `"><b:Value i:type="e:long">30279416</b:Value></a:Id>` +
		`<a:Name>Watch Blu-Ray</a:Name>` +
		`<a:Roles><a:AbstractActivityRole i:type="a:DisplayActivityRole"><a:Name>HDMI 4</a:Name></a:AbstractActivityRole></a:Roles>` +
		`<a:Type>WatchTV</a:Type>`)

	out, err := editTopLevelField(inner, "Name", "Movies")
	if err != nil {
		t.Fatalf("editTopLevelField: %v", err)
	}
	// Only the top-level <Name> changed: the nested SelectedInput-style <Name>HDMI 4</a:Name> in the
	// Roles subtree is untouched, and reversing the one edit reproduces the input byte-for-byte.
	if !bytes.Contains(out, []byte(`<a:Name>HDMI 4</a:Name>`)) {
		t.Errorf("a nested <Name> was wrongly edited:\n%s", out)
	}
	if rev := bytesReplaceOnce(out, []byte(`<a:Name>Movies</a:Name>`), []byte(`<a:Name>Watch Blu-Ray</a:Name>`)); !bytes.Equal(rev, inner) {
		t.Errorf("top-level field edit changed more than <Name>\n got: %s\nwant: %s", out, inner)
	}
}

func TestEditActivityRoleNotFound(t *testing.T) {
	inner := []byte(`<a:Roles><a:AbstractActivityRole i:type="a:VolumeActivityRole"><a:PowerOnOrder>1</a:PowerOnOrder></a:AbstractActivityRole></a:Roles>`)
	on := 2
	if _, err := editActivityRole(inner, RoleEdit{Type: "DisplayActivityRole", PowerOnOrder: &on}); err == nil {
		t.Error("expected error when the role type is absent")
	}
}

// TestUpdateButtonCommands drives the full write composition against an httptest router:
// bootstrap (GetMyHousehold) -> read (GetButtonMaps) -> persist (SaveButtonMaps). It asserts the
// edited command and the filled surface id land in the SaveButtonMaps body.
func TestUpdateButtonCommands(t *testing.T) {
	dc := `http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data`
	maps2001 := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<GetButtonMapsResponse xmlns="http://tempuri.org/"><GetButtonMapsResult xmlns:a="urn:ubm" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">` +
		`<a:AbstractButtonMap i:type="a:DeviceButtonMap"><a:ButtonMapIdentifier>device_2001</a:ButtonMapIdentifier>` +
		`<a:ButtonMapSurfaceId i:nil="true" xmlns:b="` + dc + `"/>` +
		`<a:Buttons><a:AbstractRemoteButton><a:ButtonAction i:type="a:ButtonCommandAction"><a:CommandName>PowerOff</a:CommandName></a:ButtonAction><a:ButtonKey>Power</a:ButtonKey></a:AbstractRemoteButton></a:Buttons>` +
		`<a:SurfaceId i:nil="true" xmlns:b="` + dc + `"/>` +
		`<a:DeviceId xmlns:b="` + dc + `"><b:Value>2001</b:Value></a:DeviceId>` +
		`</a:AbstractButtonMap></GetButtonMapsResult></GetButtonMapsResponse></s:Body></s:Envelope>`

	var savedAction, savedBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := strings.Trim(r.Header.Get("SOAPAction"), `"`)
		switch action {
		case ActionGetMyHousehold:
			io.WriteString(w, sampleHouseholdXML) // account 111 / surface 333 / devices 2001,2002
		case ActionGetButtonMaps:
			io.WriteString(w, maps2001)
		case ActionSaveButtonMaps:
			b, _ := io.ReadAll(r.Body)
			savedAction, savedBody = action, string(b)
			io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><SaveButtonMapsResponse xmlns="http://tempuri.org/"/></s:Body></s:Envelope>`)
		default:
			t.Errorf("unexpected SOAPAction %q", action)
		}
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, AllowWrites: true})
	if err := c.UpdateButtonCommands("2001", []ButtonEdit{{ButtonKey: "Power", Command: "PowerToggle"}}); err != nil {
		t.Fatalf("UpdateButtonCommands: %v", err)
	}
	if savedAction != ActionSaveButtonMaps {
		t.Fatalf("SaveButtonMaps was not called (got action %q)", savedAction)
	}
	if !strings.Contains(savedBody, "<a:CommandName>PowerToggle</a:CommandName>") {
		t.Errorf("save body missing the edited command:\n%s", savedBody)
	}
	if strings.Contains(savedBody, "PowerOff") {
		t.Errorf("save body still has the old command PowerOff")
	}
	// surface id 333 (from the household) filled into the previously-nil surface wrappers.
	if !strings.Contains(savedBody, "<b:Value i:type=\"d:long\" xmlns:d=\"http://www.w3.org/2001/XMLSchema\">333</b:Value>") {
		t.Errorf("save body missing the filled surface id 333:\n%s", savedBody)
	}
	if strings.Contains(savedBody, `i:nil="true"`) {
		t.Errorf("save body still has a nil surface wrapper")
	}
}

// TestRestoreButtonMapsToDefault asserts the restore op posts RestoreToDefaultButtonMaps with the
// buttonMapIds collection — each an AbstractId discriminated as ButtonMapId (the UI's exact call,
// recovered from the decompiled client). It is gated by AllowWrites.
func TestRestoreButtonMapsToDefault(t *testing.T) {
	var gotAction, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAction = strings.Trim(r.Header.Get("SOAPAction"), `"`)
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><RestoreToDefaultButtonMapsResponse xmlns="http://tempuri.org/"/></s:Body></s:Envelope>`)
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, AllowWrites: true})
	if err := c.RestoreButtonMapsToDefault([]string{"52907867"}); err != nil {
		t.Fatalf("RestoreButtonMapsToDefault: %v", err)
	}
	if gotAction != ActionRestoreToDefaultButtonMaps {
		t.Fatalf("SOAPAction = %q, want %q", gotAction, ActionRestoreToDefaultButtonMaps)
	}
	// The collection item is an AbstractId typed as ButtonMapId carrying the id value.
	if !strings.Contains(gotBody, `<buttonMapIds>`) {
		t.Errorf("body missing <buttonMapIds>:\n%s", gotBody)
	}
	if !strings.Contains(gotBody, `i:type="x:ButtonMapId"`) {
		t.Errorf("body missing the ButtonMapId discriminator:\n%s", gotBody)
	}
	if !strings.Contains(gotBody, `>52907867</Value>`) {
		t.Errorf("body missing the button-map id value:\n%s", gotBody)
	}
}

// TestRestoreButtonMapsToDefaultGated confirms the write gate blocks the op without AllowWrites.
func TestRestoreButtonMapsToDefaultGated(t *testing.T) {
	c := NewClient(Config{AllowLive: true}) // AllowWrites false
	if err := c.RestoreButtonMapsToDefault([]string{"1"}); err == nil {
		t.Fatal("expected the write gate to refuse RestoreButtonMapsToDefault without AllowWrites")
	}
}

// TestUpdateActivity drives the activity write composition: bootstrap (GetMyHousehold) -> read
// (SimpleGetActivities) -> persist (SaveActivities), asserting the edited fields + accountId land.
func TestUpdateActivity(t *testing.T) {
	acts := `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
		`<SimpleGetActivitiesResponse xmlns="http://tempuri.org/"><SimpleGetActivitiesResult xmlns:a="` + DCActivity + `" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">` +
		`<a:Activity><a:Id xmlns:b="` + dcCommonNS + `"><b:Value>3001</b:Value></a:Id><a:Name>Watch Blu-Ray</a:Name><a:ActivityOrder>1</a:ActivityOrder></a:Activity>` +
		`</SimpleGetActivitiesResult></SimpleGetActivitiesResponse></s:Body></s:Envelope>`

	var savedAction, savedBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.Trim(r.Header.Get("SOAPAction"), `"`) {
		case ActionGetMyHousehold:
			io.WriteString(w, sampleHouseholdXML) // accountId 111
		case ActionSimpleGetActivities:
			io.WriteString(w, acts)
		case ActionSaveActivities:
			b, _ := io.ReadAll(r.Body)
			savedAction, savedBody = ActionSaveActivities, string(b)
			io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><SaveActivitiesResponse xmlns="http://tempuri.org/"/></s:Body></s:Envelope>`)
		}
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, AllowLive: true, AllowWrites: true})
	if err := c.UpdateActivity("3001", ActivityEdit{"Name": "Movies", "ActivityOrder": "2"}); err != nil {
		t.Fatalf("UpdateActivity: %v", err)
	}
	if savedAction != ActionSaveActivities {
		t.Fatal("SaveActivities was not called")
	}
	if !strings.Contains(savedBody, "<a:Name>Movies</a:Name>") {
		t.Errorf("save body missing renamed activity:\n%s", savedBody)
	}
	if !strings.Contains(savedBody, "<a:ActivityOrder>2</a:ActivityOrder>") {
		t.Errorf("save body missing reordered activity")
	}
	if strings.Contains(savedBody, "Watch Blu-Ray") || strings.Contains(savedBody, "<a:ActivityOrder>1<") {
		t.Errorf("save body still has the old name/order")
	}
	if !strings.Contains(savedBody, "111") { // accountId from the household
		t.Errorf("save body missing accountId")
	}
}
