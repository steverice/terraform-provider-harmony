package provider

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestAccConfigDataSource reads the account's household bootstrap via the harmony_config data
// source and asserts the scoping ids are populated and the remote matches the target hub. This is
// a read-only acceptance test (no hub mutation). Runs only with TF_ACC + a playground target.
func TestAccConfigDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `data "harmony_config" "current" {}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.harmony_config.current", "account_id"),
					resource.TestCheckResourceAttrSet("data.harmony_config.current", "skin_id"),
					resource.TestCheckResourceAttrSet("data.harmony_config.current", "surface_id"),
					resource.TestCheckResourceAttr("data.harmony_config.current", "remote_id", os.Getenv("HARMONY_REMOTE_ID")),
				),
			},
		},
	})
}
