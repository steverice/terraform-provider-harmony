package provider

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

// minimalHouseholdXML is just enough GetMyHousehold for the bootstrap to resolve account 111 /
// remote 222 (registerSuccessfulSync needs the accountId). Parsing matches on local names.
const minimalHouseholdXML = `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>` +
	`<GetMyHouseholdResponse xmlns="http://tempuri.org/"><GetMyHouseholdResult>` +
	`<Accounts><Account><Id><Value>111</Value></Id>` +
	`<Remotes><Remote><Id><Value>222</Value></Id><SkinId>97</SkinId>` +
	`<Surfaces><Surface><Id><Value>333</Value></Id></Surface></Surfaces></Remote></Remotes>` +
	`</Account></Accounts></GetMyHouseholdResult></GetMyHouseholdResponse></s:Body></s:Envelope>`

func syncResult(w http.ResponseWriter, op, value string) {
	io.WriteString(w, fmt.Sprintf(
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>`+
			`<%sResponse xmlns="http://tempuri.org/"><%sResult>%s</%sResult></%sResponse>`+
			`</s:Body></s:Envelope>`, op, op, value, op, op))
}

// TestAccSyncResource is HERMETIC: it points the provider at an httptest server mocking the whole
// MyHarmony compile+sync flow, so it exercises the harmony_sync resource (the guard + the full
// StartCompileAndSync orchestration + Read/Delete) at the provider layer with NO live service and
// NO physical hub. This is the sync coverage we can't get live until a real hub is available.
func TestAccSyncResource(t *testing.T) {
	var actions []string
	syncReq := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := strings.Trim(r.Header.Get("SOAPAction"), `"`)
		actions = append(actions, action)
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		switch action {
		case harmony.ActionGetMyHousehold:
			io.WriteString(w, minimalHouseholdXML)
		case harmony.ActionIsUserConfigChanged:
			syncResult(w, "IsUserConfigChanged", "true")
		case harmony.ActionStartCompileLocale:
			syncResult(w, "StartCompileWithLocale", "ok")
		case harmony.ActionIsRemoteSyncRequired:
			// Two guards see "required" (the resource's own + StartCompileAndSync's); the poll then
			// sees the hub has pulled the compile (sync complete).
			syncReq++
			v := "false"
			if syncReq <= 2 {
				v = "true"
			}
			syncResult(w, "IsRemoteSyncRequired", v)
		case harmony.ActionSetRemoteSyncRequired:
			syncResult(w, "SetRemoteSyncRequired", "true")
		case harmony.ActionRegisterSuccessSync:
			syncResult(w, "RegisterSuccessfulSync", "true")
		default:
			t.Errorf("unexpected SOAPAction %q", action)
		}
	}))
	defer srv.Close()

	// Point the provider at the mock, no creds (ensureLogin no-ops), writes enabled.
	t.Setenv("HARMONY_BASE_URL", srv.URL)
	t.Setenv("HARMONY_ALLOW_WRITES", "1")
	t.Setenv("HARMONY_REMOTE_ID", "222")
	t.Setenv("HARMONY_EMAIL", "")
	t.Setenv("HARMONY_PASSWORD", "")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `resource "harmony_sync" "test" { triggers = { rev = "1" } }`,
				Check:  resource.TestCheckResourceAttr("harmony_sync.test", "id", "synced"),
			},
		},
	})

	// The compile+push orchestration must have actually run (guard saw sync required → compile → push).
	for _, want := range []string{harmony.ActionStartCompileLocale, harmony.ActionSetRemoteSyncRequired, harmony.ActionRegisterSuccessSync} {
		found := false
		for _, a := range actions {
			if a == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("sync orchestration did not call %q; calls were %v", want, actions)
		}
	}
}
