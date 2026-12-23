package teamcity

import (
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"testing"
)

func TestAccRole_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "teamcity_role" "test" {
	name = "Test Role"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_role.test", "name", "Test Role"),
					resource.TestCheckResourceAttr("teamcity_role.test", "id", "TEST_ROLE"),
				),
			},
			{
				Config: providerConfig + `
resource "teamcity_role" "test" {
	name = "Test Role"
	included = ["PROJECT_DEVELOPER", "AGENT_MANAGER"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_role.test", "included.#", "2"),
					resource.TestCheckTypeSetElemAttr("teamcity_role.test", "included.*", "PROJECT_DEVELOPER"),
					resource.TestCheckTypeSetElemAttr("teamcity_role.test", "included.*", "AGENT_MANAGER"),
				),
			},
			{
				Config: providerConfig + `
resource "teamcity_role" "test" {
	name = "Test Role"
	permissions = ["view_all_users", "assign_investigation"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_role.test", "permissions.#", "2"),
					resource.TestCheckTypeSetElemAttr("teamcity_role.test", "permissions.*", "view_all_users"),
					resource.TestCheckTypeSetElemAttr("teamcity_role.test", "permissions.*", "assign_investigation"),
				),
			},
			{
				Config: providerConfig + `
resource "teamcity_role" "test" {
	name = "Test Role"
	permissions = ["view_all_users", "view_project"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_role.test", "permissions.#", "2"),
					resource.TestCheckTypeSetElemAttr("teamcity_role.test", "permissions.*", "view_all_users"),
					resource.TestCheckTypeSetElemAttr("teamcity_role.test", "permissions.*", "view_project"),
				),
			},
		},
	})
}

func TestAccRole_createWithPermissions(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "teamcity_role" "runner" {
  name        = "Test Runner"
  permissions = ["view_project", "run_build", "view_build_runtime_data"]
}
resource "teamcity_role" "viewer" {
  name        = "Test Viewer"
  included    = ["PROJECT_VIEWER"]
  permissions = ["run_build"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_role.runner", "permissions.#", "3"),
					resource.TestCheckTypeSetElemAttr("teamcity_role.viewer", "included.*", "PROJECT_VIEWER"),
					resource.TestCheckTypeSetElemAttr("teamcity_role.viewer", "permissions.*", "run_build"),
				),
			},
		},
	})
}
