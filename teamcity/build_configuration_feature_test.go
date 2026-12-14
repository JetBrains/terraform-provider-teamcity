package teamcity

import (
	"fmt"
	"strings"
	"testing"

	"terraform-provider-teamcity/models"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccBuildConfigurationFeature_basic(t *testing.T) {
	projectName := "TestProjectFeature"
	buildConfName := "TestBuildConfFeature"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
                    resource "teamcity_project" "test" {
                        name = "%s"
                    }

                    resource "teamcity_build_configuration" "test" {
                        name       = "%s"
                        project_id = teamcity_project.test.id
                    }

                    resource "teamcity_build_configuration_feature" "test" {
                        build_configuration_id = teamcity_build_configuration.test.id
                        type                   = "swabra"
                        properties = {
                            "swabra.enabled" = "true"
                            "swabra.strict"  = "true"
                        }
                    }
                `, projectName, buildConfName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("teamcity_build_configuration_feature.test", "id"),
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.test", "type", "swabra"),
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.test", "properties.swabra.enabled", "true"),
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.test", "properties.swabra.strict", "true"),
				),
			},
			{
				ResourceName:      "teamcity_build_configuration_feature.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: providerConfig + fmt.Sprintf(`
                    resource "teamcity_project" "test" {
                        name = "%s"
                    }

                    resource "teamcity_build_configuration" "test" {
                        name       = "%s"
                        project_id = teamcity_project.test.id
                    }

                    resource "teamcity_build_configuration_feature" "test" {
                        build_configuration_id = teamcity_build_configuration.test.id
                        type                   = "swabra"
                        properties = {
                            "swabra.enabled" = "false"
                        }
                    }
                `, projectName, buildConfName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.test", "properties.swabra.enabled", "false"),
					resource.TestCheckNoResourceAttr("teamcity_build_configuration_feature.test", "properties.swabra.strict"),
				),
			},
		},
	})
}

// Regression test: a feature declared with an empty `properties = {}` map
// (e.g. perfmon, which needs no properties) must not produce a perpetual plan
// diff on subsequent runs. Previously Read overwrote the empty map with
// MapNull when the server returned no properties, breaking null-vs-empty
// equality in Terraform's diff engine.
func TestAccBuildConfigurationFeature_emptyPropertiesNoDrift(t *testing.T) {
	projectName := "TestProjectFeatureEmpty"
	buildConfName := "TestBuildConfFeatureEmpty"

	cfg := providerConfig + fmt.Sprintf(`
        resource "teamcity_project" "test" {
            name = "%s"
        }
        resource "teamcity_build_configuration" "test" {
            name       = "%s"
            project_id = teamcity_project.test.id
        }
        resource "teamcity_build_configuration_feature" "perfmon" {
            build_configuration_id = teamcity_build_configuration.test.id
            type                   = "perfmon"
            properties             = {}
        }
    `, projectName, buildConfName)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.perfmon", "type", "perfmon"),
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.perfmon", "properties.%", "0"),
				),
			},
			{
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// Regression test: TeamCity never returns the value of a `secure:*` property, so the
// provider must keep the configured value in state when TeamCity returns the blank key,
// and detect drift if the key is removed out-of-band on the server.
func TestAccBuildConfigurationFeature_securePropertyKeptInState(t *testing.T) {
	projectName := "TestProjectFeatureSecure"
	buildConfName := "TestBuildConfFeatureSecure"
	var capturedBuildTypeID, capturedFeatureID string

	cfg := func(token string) string {
		return providerConfig + fmt.Sprintf(`
            resource "teamcity_project" "test" {
                name = "%s"
            }
            resource "teamcity_build_configuration" "test" {
                name       = "%s"
                project_id = teamcity_project.test.id
            }
            resource "teamcity_build_configuration_feature" "github_status" {
                build_configuration_id = teamcity_build_configuration.test.id
                type                   = "commit-status-publisher"
                properties = {
                    "publisherId"                = "githubStatusPublisher"
                    "github_authentication_type" = "token"
                    "github_host"                = "https://api.github.com"
                    "secure:github_access_token" = "%s"
                }
            }
        `, projectName, buildConfName, token)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg("%TEST-PAT%"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.github_status", "properties.secure:github_access_token", "%TEST-PAT%"),
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.github_status", "properties.github_host", "https://api.github.com"),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["teamcity_build_configuration_feature.github_status"]
						if !ok {
							return fmt.Errorf("feature resource not found in state")
						}
						parts := strings.SplitN(rs.Primary.ID, "/", 2)
						if len(parts) != 2 {
							return fmt.Errorf("unexpected feature ID format: %q", rs.Primary.ID)
						}
						capturedBuildTypeID = parts[0]
						capturedFeatureID = parts[1]
						return nil
					},
				),
			},
			{
				Config: cfg("%TEST-PAT%"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// Remove the secure property out-of-band on TeamCity and verify Read detects the drift
				// and restores the configured secret on apply.
				PreConfig: func() {
					c := testAccClientFromEnv()
					_, err := c.UpdateBuildTypeFeature(capturedBuildTypeID, capturedFeatureID, models.BuildFeatureJson{
						ID:   capturedFeatureID,
						Type: "commit-status-publisher",
						Properties: &models.Properties{Property: []models.Property{
							{Name: "publisherId", Value: "githubStatusPublisher"},
							{Name: "github_authentication_type", Value: "token"},
							{Name: "github_host", Value: "https://api.github.com"},
						}},
					})
					if err != nil {
						t.Fatalf("failed to remove secure property out-of-band: %v", err)
					}
				},
				Config: cfg("%TEST-PAT%"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectNonEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.github_status", "properties.secure:github_access_token", "%TEST-PAT%"),
				),
			},
			{
				Config: cfg("%ANOTHER-PAT%"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.github_status", "properties.secure:github_access_token", "%ANOTHER-PAT%"),
				),
			},
			{
				Config: cfg("%ANOTHER-PAT%"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func TestAccBuildConfigurationFeature_omittedProperties(t *testing.T) {
	projectName := "TestProjectFeatureOmittedProps"
	buildConfName := "TestBuildConfFeatureOmittedProps"

	cfg := providerConfig + fmt.Sprintf(`
        resource "teamcity_project" "test" {
            name = "%s"
        }
        resource "teamcity_build_configuration" "test" {
            name       = "%s"
            project_id = teamcity_project.test.id
        }
        resource "teamcity_build_configuration_feature" "perfmon" {
            build_configuration_id = teamcity_build_configuration.test.id
            type                   = "perfmon"
        }
    `, projectName, buildConfName)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_build_configuration_feature.perfmon", "type", "perfmon"),
					resource.TestCheckNoResourceAttr("teamcity_build_configuration_feature.perfmon", "properties.%"),
				),
			},
			{
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}
