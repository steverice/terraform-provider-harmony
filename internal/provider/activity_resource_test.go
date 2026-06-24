package provider

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/steverice/terraform-provider-harmony/internal/harmony"
)

// TestAccActivityResource exercises the harmony_activity rename path against the playground. The
// resource Delete is intentionally un-manage (it never deletes a real activity), so the test
// reverts the name in a second step, leaving the activity at its original name after destroy.
// Order is pinned to its current value so the plan stays stable (only the name changes).
func TestAccActivityResource(t *testing.T) {
	if os.Getenv("HARMONY_REMOTE_ID") != testAccPlaygroundRemoteID {
		t.Skipf("activity acceptance fixtures target the playground hub %s; set HARMONY_REMOTE_ID to it", testAccPlaygroundRemoteID)
	}
	const (
		activityID = "30279416" // "Watch Blu-Ray" on the playground, ActivityOrder 1
		origName   = "Watch Blu-Ray"
		order      = 1
	)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckWrites(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccActivityConfig(activityID, "Acc Test Rename", order),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("harmony_activity.test", "id", activityID),
					resource.TestCheckResourceAttr("harmony_activity.test", "name", "Acc Test Rename"),
				),
			},
			{
				// Drift: rename the activity out-of-band, then confirm refresh detects it and apply
				// reconciles back to origName (so destroy leaves it at its original name).
				PreConfig: func() {
					if err := testAccClient(t).UpdateActivity(activityID, harmony.ActivityEdit{"Name": "Drifted Name"}); err != nil {
						t.Fatalf("out-of-band drift write: %v", err)
					}
				},
				Config: testAccActivityConfig(activityID, origName, order),
				Check:  resource.TestCheckResourceAttr("harmony_activity.test", "name", origName),
			},
		},
	})
}

func testAccActivityConfig(id, name string, order int) string {
	return fmt.Sprintf(`
resource "harmony_activity" "test" {
  id    = %q
  name  = %q
  order = %d
}
`, id, name, order)
}
