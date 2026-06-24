package harmony

import "testing"

// A sanitized GetMyHousehold response: the real element structure (validated live) with
// synthetic ids — every id is the Id{IsPersisted, Value} wrapper. parseHousehold extracts the
// bootstrap ids that scope every other read.
const sampleHouseholdXML = `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
	`<GetMyHouseholdResponse xmlns="http://tempuri.org/">` +
	`<GetMyHouseholdResult xmlns:a="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.Account" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">` +
	`<a:Accounts><a:Account>` +
	`<a:Activities xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Manager.AccountManager.Contracts.Data">` +
	`<b:Activity><b:Id xmlns:c="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><c:IsPersisted>false</c:IsPersisted><c:Value i:type="d:long" xmlns:d="http://www.w3.org/2001/XMLSchema">1001</c:Value></b:Id></b:Activity>` +
	`<b:Activity><b:Id xmlns:c="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><c:Value i:type="d:long" xmlns:d="http://www.w3.org/2001/XMLSchema">1002</c:Value></b:Id></b:Activity>` +
	`</a:Activities>` +
	`<a:Devices>` +
	`<a:Device><a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:Value i:type="c:long" xmlns:c="http://www.w3.org/2001/XMLSchema">2001</b:Value></a:Id></a:Device>` +
	`<a:Device><a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:Value i:type="c:long" xmlns:c="http://www.w3.org/2001/XMLSchema">2002</b:Value></a:Id></a:Device>` +
	`</a:Devices>` +
	`<a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:IsPersisted>true</b:IsPersisted><b:Value i:type="c:long" xmlns:c="http://www.w3.org/2001/XMLSchema">111</b:Value></a:Id>` +
	`<a:Remotes><a:Remote>` +
	`<a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:Value i:type="c:long" xmlns:c="http://www.w3.org/2001/XMLSchema">222</b:Value></a:Id>` +
	`<a:SkinId>97</a:SkinId>` +
	`<a:Surfaces><a:Surface><a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:Value i:type="c:long" xmlns:c="http://www.w3.org/2001/XMLSchema">333</b:Value></a:Id></a:Surface></a:Surfaces>` +
	`</a:Remote></a:Remotes>` +
	`</a:Account></a:Accounts>` +
	`</GetMyHouseholdResult></GetMyHouseholdResponse></s:Body></s:Envelope>`

// A second account/hub appended to the household, to exercise account selection by remote id.
const sampleHousehold2XML = `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
	`<GetMyHouseholdResponse xmlns="http://tempuri.org/">` +
	`<GetMyHouseholdResult xmlns:a="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.DataContract.Account" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">` +
	`<a:Accounts>` +
	// account A (id 111) — remote 222, "Parents"
	`<a:Account>` +
	`<a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:Value>111</b:Value></a:Id>` +
	`<a:Remotes><a:Remote>` +
	`<a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:Value>222</b:Value></a:Id>` +
	`<a:SkinId>97</a:SkinId>` +
	`<a:Surfaces><a:Surface><a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:Value>333</b:Value></a:Id></a:Surface></a:Surfaces>` +
	`</a:Remote></a:Remotes></a:Account>` +
	// account B (id 444) — remote 555, "Dover Den"
	`<a:Account>` +
	`<a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:Value>444</b:Value></a:Id>` +
	`<a:Remotes><a:Remote>` +
	`<a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:Value>555</b:Value></a:Id>` +
	`<a:SkinId>98</a:SkinId>` +
	`<a:Surfaces><a:Surface><a:Id xmlns:b="http://schemas.datacontract.org/2004/07/Logitech.Harmony.Services.Common.Contracts.Data"><b:Value>666</b:Value></a:Id></a:Surface></a:Surfaces>` +
	`</a:Remote></a:Remotes></a:Account>` +
	`</a:Accounts></GetMyHouseholdResult></GetMyHouseholdResponse></s:Body></s:Envelope>`

func TestParseHouseholdSelectByRemote(t *testing.T) {
	// Target the SECOND account's remote (555) — must select account 444, not the first.
	h, err := parseHousehold([]byte(sampleHousehold2XML), "555")
	if err != nil {
		t.Fatalf("parseHousehold: %v", err)
	}
	if h.AccountID != "444" || h.RemoteID != "555" || h.SkinID != "98" || h.SurfaceID != "666" {
		t.Errorf("selected = {acct:%s remote:%s skin:%s surface:%s}, want {444 555 98 666}", h.AccountID, h.RemoteID, h.SkinID, h.SurfaceID)
	}
}

func TestParseHouseholdUnknownRemote(t *testing.T) {
	if _, err := parseHousehold([]byte(sampleHousehold2XML), "999"); err == nil {
		t.Error("expected error selecting a remote id not in the household")
	}
}

func TestParseHousehold(t *testing.T) {
	// No target -> falls back to the first account with a remote.
	h, err := parseHousehold([]byte(sampleHouseholdXML), "")
	if err != nil {
		t.Fatalf("parseHousehold: %v", err)
	}
	if h.AccountID != "111" {
		t.Errorf("AccountID = %q, want 111", h.AccountID)
	}
	if h.RemoteID != "222" {
		t.Errorf("RemoteID = %q, want 222", h.RemoteID)
	}
	if h.SkinID != "97" {
		t.Errorf("SkinID = %q, want 97", h.SkinID)
	}
	if h.SurfaceID != "333" {
		t.Errorf("SurfaceID = %q, want 333", h.SurfaceID)
	}
	if len(h.ActivityIDs) != 2 || h.ActivityIDs[0] != "1001" || h.ActivityIDs[1] != "1002" {
		t.Errorf("ActivityIDs = %v, want [1001 1002]", h.ActivityIDs)
	}
	if len(h.DeviceIDs) != 2 || h.DeviceIDs[0] != "2001" || h.DeviceIDs[1] != "2002" {
		t.Errorf("DeviceIDs = %v, want [2001 2002]", h.DeviceIDs)
	}
}
