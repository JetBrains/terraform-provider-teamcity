package teamcity

import (
	"fmt"
	"os"
	"regexp"
	"terraform-provider-teamcity/client"
	"terraform-provider-teamcity/models"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func newTestAccClient(t *testing.T) client.Client {
	t.Helper()
	return client.NewClient(
		os.Getenv("TEAMCITY_HOST"),
		os.Getenv("TEAMCITY_TOKEN"),
		os.Getenv("TEAMCITY_USERNAME"),
		os.Getenv("TEAMCITY_PASSWORD"),
		0,
	)
}

func setupProjectWithVersionedSettings(t *testing.T, projectID, syncMode string) {
	t.Helper()
	if os.Getenv("TF_ACC") == "" {
		return
	}

	c := newTestAccClient(t)
	parentID := "_Root"
	id := projectID
	if _, err := c.NewProject(models.ProjectJson{
		Name:          projectID,
		Id:            &id,
		ParentProject: &models.ProjectJson{Id: &parentID},
	}); err != nil {
		t.Fatalf("failed creating project %q: %v", projectID, err)
	}
	t.Cleanup(func() {
		_ = c.DeleteProject(projectID)
	})

	switch syncMode {
	case "disabled":
		if _, err := c.SetVersionedSettings(projectID, models.VersionedSettingsJson{
			SynchronizationMode: "disabled",
		}); err != nil {
			t.Fatalf("failed disabling versioned settings on %q: %v", projectID, err)
		}
	case "enabled":
		// Kotlin DSL with overrideInVCS requires the VCS root ID to carry the "<projectID>_" prefix
		// and does not require a reachable remote repository.
		vcsID := projectID + "_Vcs"
		vcs, err := c.NewVcsRoot(client.VcsRoot{
			Id:      &vcsID,
			Name:    "Vcs",
			VcsName: "jetbrains.git",
			Project: client.ProjectLocator{Id: projectID},
			Properties: models.Properties{
				Property: []models.Property{
					{Name: "url", Value: "https://example.invalid/repo.git"},
					{Name: "branch", Value: "refs/heads/main"},
					{Name: "authMethod", Value: "ANONYMOUS"},
				},
			},
		})
		if err != nil {
			t.Fatalf("failed creating VCS root %q: %v", vcsID, err)
		}

		format := "kotlin"
		allowUI := true
		storeOutside := true
		mode := "alwaysUseCurrent"
		decision := "overrideInVCS"
		if _, err := c.SetVersionedSettings(projectID, models.VersionedSettingsJson{
			SynchronizationMode:         "enabled",
			VcsRootId:                   vcs.Id,
			Format:                      &format,
			AllowUIEditing:              &allowUI,
			StoreSecureValuesOutsideVcs: &storeOutside,
			BuildSettingsMode:           &mode,
			ImportDecision:              &decision,
		}); err != nil {
			t.Fatalf("failed enabling versioned settings on %q: %v", projectID, err)
		}
	default:
		t.Fatalf("unsupported syncMode %q", syncMode)
	}
}

func TestAccContextParameters_versionedSettingsDisabled(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "teamcity_project" "test" {
	name = "Context Params Disabled Test"
	id   = "ContextParamsDisabledTest"
}

resource "teamcity_context_parameters" "test" {
	project_id = teamcity_project.test.id
	params = {
		a = "1"
		b = "user"
	}
}
`,
				ExpectError: regexp.MustCompile(`Versioned settings are not enabled`),
			},
		},
	})
}

func TestAccContextParameters_explicitlyDisabled(t *testing.T) {
	const projectID = "ContextParamsExplicitlyDisabledTest"
	setupProjectWithVersionedSettings(t, projectID, "disabled")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "teamcity_context_parameters" "test" {
	project_id = %q
	params = {
		a = "1"
	}
}
`, projectID),
				ExpectError: regexp.MustCompile(`Versioned settings are not enabled`),
			},
		},
	})
}

func TestAccContextParameters_basic(t *testing.T) {
	const projectID = "ContextParamsBasicTest"
	setupProjectWithVersionedSettings(t, projectID, "enabled")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			c := newTestAccClient(t)
			params, err := c.GetContextParams(projectID)
			if err != nil {
				return fmt.Errorf("failed reading context params after destroy: %w", err)
			}
			if len(params) != 0 {
				return fmt.Errorf("expected empty context params after destroy, got %v", params)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: providerConfig + fmt.Sprintf(`
resource "teamcity_context_parameters" "test" {
	project_id = %q
	params = {
		a = "1"
		b = "user"
	}
}
`, projectID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_context_parameters.test", "project_id", projectID),
					resource.TestCheckResourceAttr("teamcity_context_parameters.test", "params.%", "2"),
					resource.TestCheckResourceAttr("teamcity_context_parameters.test", "params.a", "1"),
					resource.TestCheckResourceAttr("teamcity_context_parameters.test", "params.b", "user"),
				),
			},
			// Verify no drift on re-plan
			{
				Config: providerConfig + fmt.Sprintf(`
resource "teamcity_context_parameters" "test" {
	project_id = %q
	params = {
		a = "1"
		b = "user"
	}
}
`, projectID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			// Update params
			{
				Config: providerConfig + fmt.Sprintf(`
resource "teamcity_context_parameters" "test" {
	project_id = %q
	params = {
		a = "2"
		c = "added"
	}
}
`, projectID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_context_parameters.test", "params.%", "2"),
					resource.TestCheckResourceAttr("teamcity_context_parameters.test", "params.a", "2"),
					resource.TestCheckResourceAttr("teamcity_context_parameters.test", "params.c", "added"),
					resource.TestCheckNoResourceAttr("teamcity_context_parameters.test", "params.b"),
				),
			},
			// Import state
			{
				Config: providerConfig + fmt.Sprintf(`
resource "teamcity_context_parameters" "test" {
	project_id = %q
	params = {
		a = "2"
		c = "added"
	}
}
`, projectID),
				ResourceName:                         "teamcity_context_parameters.test",
				ImportState:                          true,
				ImportStateId:                        projectID,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "project_id",
			},
			// Empty params map
			{
				Config: providerConfig + fmt.Sprintf(`
resource "teamcity_context_parameters" "test" {
	project_id = %q
	params     = {}
}
`, projectID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_context_parameters.test", "params.%", "0"),
				),
			},
			// Verify no drift with empty params map
			{
				Config: providerConfig + fmt.Sprintf(`
resource "teamcity_context_parameters" "test" {
	project_id = %q
	params     = {}
}
`, projectID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccContextParameters_disabledOutOfBand(t *testing.T) {
	const projectID = "ContextParamsDisabledOutOfBandTest"
	setupProjectWithVersionedSettings(t, projectID, "enabled")

	config := providerConfig + fmt.Sprintf(`
resource "teamcity_context_parameters" "test" {
	project_id = %q
	params = {
		a = "1"
	}
}
`, projectID)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("teamcity_context_parameters.test", "params.a", "1"),
				),
			},
			{
				PreConfig: func() {
					c := newTestAccClient(t)
					if _, err := c.SetVersionedSettings(projectID, models.VersionedSettingsJson{
						SynchronizationMode: "disabled",
					}); err != nil {
						t.Fatalf("failed disabling versioned settings out-of-band: %v", err)
					}
				},
				Config:      config,
				ExpectError: regexp.MustCompile(`Versioned settings are not enabled`),
			},
		},
	})
}
