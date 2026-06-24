package provider

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

// testAccProtoV6ProviderFactories wires the in-process provider for the acceptance framework.
var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"harmony": providerserver.NewProtocol6WithError(New("test")()),
}

// doverDenRemoteID is the owner's PRODUCTION hub — acceptance tests must never run against it.
const doverDenRemoteID = "12016921"

// testAccPreCheck guards every acceptance test: it requires live creds + a target remote and
// refuses to run against the production Dover Den hub. Acceptance tests hit the LIVE MyHarmony
// cloud, so they only run with TF_ACC set (the framework enforces that) AND pointed at a
// throwaway/playground hub. Read tests additionally need HARMONY_ALLOW_LIVE.
func testAccPreCheck(t *testing.T) {
	t.Helper()
	for _, v := range []string{"HARMONY_EMAIL", "HARMONY_PASSWORD", "HARMONY_REMOTE_ID"} {
		if os.Getenv(v) == "" {
			t.Fatalf("%s must be set for acceptance tests", v)
		}
	}
	if os.Getenv("HARMONY_REMOTE_ID") == doverDenRemoteID {
		t.Fatalf("refusing to run acceptance tests against the Dover Den hub (%s) — point HARMONY_REMOTE_ID at a playground", doverDenRemoteID)
	}
	if os.Getenv("HARMONY_ALLOW_LIVE") != "1" && os.Getenv("HARMONY_ALLOW_WRITES") != "1" {
		t.Fatal("HARMONY_ALLOW_LIVE=1 (or HARMONY_ALLOW_WRITES=1) required so the provider may make live reads")
	}
}

// testAccPreCheckWrites adds the write gate for mutating acceptance tests.
func testAccPreCheckWrites(t *testing.T) {
	t.Helper()
	testAccPreCheck(t)
	if os.Getenv("HARMONY_ALLOW_WRITES") != "1" {
		t.Fatal("HARMONY_ALLOW_WRITES=1 required for write acceptance tests")
	}
}

// testAccClient builds a live client from the same env the provider reads — used by CheckDestroy
// to verify the hub state out-of-band.
func testAccClient(t *testing.T) *harmony.Client {
	t.Helper()
	c := harmony.NewClient(harmony.Config{
		Email:       os.Getenv("HARMONY_EMAIL"),
		Password:    os.Getenv("HARMONY_PASSWORD"),
		RemoteID:    os.Getenv("HARMONY_REMOTE_ID"),
		AllowLive:   true,
		AllowWrites: true,
	})
	if err := c.Login(); err != nil {
		t.Fatalf("test client login: %v", err)
	}
	return c
}
