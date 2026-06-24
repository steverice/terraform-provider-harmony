package provider

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

// testAccPlaygroundRemoteID is the parents' throwaway hub the button-map fixtures target.
const testAccPlaygroundRemoteID = "10862593"

// TestAccButtonMapResource exercises the full harmony_button_map lifecycle against the playground:
// Create writes a device override (Menu -> Clear), the post-apply refresh confirms it persisted
// (stable plan), and the framework's Destroy drives the Delete path, which restores the device map
// to its system default — verified out-of-band by CheckDestroy. Self-cleaning; runs only on the
// known playground hub (the device/button ids are fixtures of that hub).
func TestAccButtonMapResource(t *testing.T) {
	if os.Getenv("HARMONY_REMOTE_ID") != testAccPlaygroundRemoteID {
		t.Skipf("button-map acceptance fixtures target the playground hub %s; set HARMONY_REMOTE_ID to it", testAccPlaygroundRemoteID)
	}
	const device = "46091040" // a device on the playground; its Menu button defaults to command "Menu"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckWrites(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckButtonMapRestored(t, device),
		Steps: []resource.TestStep{
			{
				// Create: bind Menu -> Clear. The framework re-plans after apply and fails on a
				// non-empty plan, so this step also proves idempotency (the write persisted exactly).
				Config: testAccButtonMapConfig(device, "Clear"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("harmony_button_map.test", "device_id", device),
					resource.TestCheckResourceAttr("harmony_button_map.test", "id", "device_"+device),
					resource.TestCheckResourceAttr("harmony_button_map.test", "button.0.name", "Menu"),
					resource.TestCheckResourceAttr("harmony_button_map.test", "button.0.command", "Clear"),
				),
			},
			{
				// Update in place: re-bind Menu -> Display (another real command on this device).
				Config: testAccButtonMapConfig(device, "Display"),
				Check:  resource.TestCheckResourceAttr("harmony_button_map.test", "button.0.command", "Display"),
			},
			{
				// Drift: mutate the binding out-of-band (Menu -> Return) before this step. The
				// refresh must detect the drift and the apply must reconcile it back to Display.
				PreConfig: func() {
					if err := testAccClient(t).UpdateButtonCommands(device, []harmony.ButtonEdit{{ButtonKey: "Menu", Command: "Return"}}); err != nil {
						t.Fatalf("out-of-band drift write: %v", err)
					}
				},
				Config: testAccButtonMapConfig(device, "Display"),
				Check:  resource.TestCheckResourceAttr("harmony_button_map.test", "button.0.command", "Display"),
			},
			{
				// Import by the device map identifier reconstructs device_id + id. The managed
				// buttons aren't part of the identity (carry-through), so they're verify-ignored.
				ResourceName:            "harmony_button_map.test",
				ImportState:             true,
				ImportStateId:           "device_" + device,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"button"},
			},
		},
	})
}

// TestAccButtonMapValidators is hermetic (config validation only, no cloud): a button map must be
// bound to exactly one of activity_id / device_id — both-set and neither-set are rejected at plan.
func TestAccButtonMapValidators(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `resource "harmony_button_map" "t" {
  activity_id = "1"
  device_id   = "2"
}`,
				ExpectError: regexp.MustCompile(`(?i)exactly one of`),
			},
			{
				Config:      `resource "harmony_button_map" "t" {}`,
				ExpectError: regexp.MustCompile(`(?i)exactly one of`),
			},
		},
	})
}

func testAccButtonMapConfig(device, command string) string {
	return fmt.Sprintf(`
resource "harmony_button_map" "test" {
  device_id = %q
  button {
    group   = "Default"
    name    = "Menu"
    device  = %q
    command = %q
  }
}
`, device, device, command)
}

// testAccCheckButtonMapRestored confirms Destroy restored the device map to its system default
// (ButtonMapIdentifier back, no persisted override) — the real proof the Delete path worked.
func testAccCheckButtonMapRestored(t *testing.T, device string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		maps, err := testAccClient(t).GetButtonMaps()
		if err != nil {
			return err
		}
		for _, m := range maps {
			if m.DeviceID == device {
				if m.ButtonMapID != "" || m.ID == "" {
					return fmt.Errorf("device %s not restored to default after destroy: ID=%q ButtonMapID=%q", device, m.ID, m.ButtonMapID)
				}
				return nil
			}
		}
		return fmt.Errorf("device %s map not found after destroy", device)
	}
}
