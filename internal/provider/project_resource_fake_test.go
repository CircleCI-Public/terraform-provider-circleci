// Copyright (c) Circle Internet Services, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"

	"terraform-provider-circleci/internal/circleci/common"
	"terraform-provider-circleci/internal/circleci/testing/fakecircle"
)

const fakeProjectToken = "fake-project-token"

func TestOSSEnableIgnored(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		requested types.Bool
		applied   *bool
		want      bool
	}{
		{
			name:      "unset",
			requested: types.BoolNull(),
			want:      false,
		},
		{
			name:      "unknown",
			requested: types.BoolUnknown(),
			want:      false,
		},
		{
			name:      "explicit false",
			requested: types.BoolValue(false),
			applied:   common.Bool(false),
			want:      false,
		},
		{
			name:      "applied",
			requested: types.BoolValue(true),
			applied:   common.Bool(true),
			want:      false,
		},
		{
			name:      "left false",
			requested: types.BoolValue(true),
			applied:   common.Bool(false),
			want:      true,
		},
		{
			name:      "missing from response",
			requested: types.BoolValue(true),
			want:      true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := ossEnableIgnored(tc.requested, tc.applied)
			assert.Check(t, cmp.Equal(got, tc.want))
		})
	}
}

func TestAccProjectResourceOSS(t *testing.T) {
	fc := fakecircle.New(fakeProjectToken)
	srv := httptest.NewServer(fc)
	t.Cleanup(srv.Close)

	org, err := fc.AddOrg(fakecircle.NewOrg{
		Type: fakecircle.TypeCircleCI,
		Name: "oss org",
	})
	assert.NilError(t, err)

	host := srv.URL + "/api/v2"
	orgID := org.ID.String()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProjectResourceSettingsConfig(host, orgID, "oss-project", `
  oss                           = true
  forks_receive_secret_env_vars = true`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"circleci_project.test_project",
						tfjsonpath.New("name"),
						knownvalue.StringExact("oss-project"),
					),
					statecheck.ExpectKnownValue(
						"circleci_project.test_project",
						tfjsonpath.New("organization_id"),
						knownvalue.StringExact(orgID),
					),
					statecheck.ExpectKnownValue(
						"circleci_project.test_project",
						tfjsonpath.New("oss"),
						knownvalue.Bool(true),
					),
					statecheck.ExpectKnownValue(
						"circleci_project.test_project",
						tfjsonpath.New("forks_receive_secret_env_vars"),
						knownvalue.Bool(true),
					),
				},
			},
			// oss is the only setting the configuration still names, so the
			// value CircleCI holds for the one it dropped has to survive.
			// CircleCI can change forks_receive_secret_env_vars when oss
			// changes, so the plan must not promise its old value.
			{
				Config: testAccProjectResourceSettingsConfig(host, orgID, "oss-project", `
  oss = false`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"circleci_project.test_project",
							plancheck.ResourceActionUpdate,
						),
						plancheck.ExpectUnknownValue(
							"circleci_project.test_project",
							tfjsonpath.New("forks_receive_secret_env_vars"),
						),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"circleci_project.test_project",
						tfjsonpath.New("oss"),
						knownvalue.Bool(false),
					),
					statecheck.ExpectKnownValue(
						"circleci_project.test_project",
						tfjsonpath.New("forks_receive_secret_env_vars"),
						knownvalue.Bool(true),
					),
				},
			},
			{
				ResourceName:      "circleci_project.test_project",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: projectImportSlug,
			},
		},
	})
}

// TestAccProjectResourceOSSFalseWhenNotOpenSource covers oss = false on a
// project CircleCI will not let the flag be set on. The practitioner's
// configuration has to apply, be importable, and leave the other advanced
// settings alone.
func TestAccProjectResourceOSSFalseWhenNotOpenSource(t *testing.T) {
	fc := fakecircle.New(fakeProjectToken)
	srv := httptest.NewServer(fc)
	t.Cleanup(srv.Close)

	org, err := fc.AddOrg(fakecircle.NewOrg{
		Type: fakecircle.TypeCircleCI,
		Name: "closed org false",
	})
	assert.NilError(t, err)

	config := testAccProjectResourceOSSConfig(srv.URL+"/api/v2", org.ID.String(), "closed-source-false", false)
	ossFalse := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(
			"circleci_project.test_project",
			tfjsonpath.New("oss"),
			knownvalue.Bool(false),
		),
		statecheck.ExpectKnownValue(
			"circleci_project.test_project",
			tfjsonpath.New("forks_receive_secret_env_vars"),
			knownvalue.Bool(false),
		),
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:            config,
				ConfigStateChecks: ossFalse,
			},
			{
				Config:            config,
				ConfigStateChecks: ossFalse,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{
				ResourceName:      "circleci_project.test_project",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: projectImportSlug,
			},
		},
	})

	t.Run("the feature flag is never written", func(t *testing.T) {
		writes := fc.OSSWrites()
		assert.Check(t, cmp.Equal(writes, 0))
	})
}

func TestAccProjectResourceOSSNotOpenSource(t *testing.T) {
	fc := fakecircle.New(fakeProjectToken)
	srv := httptest.NewServer(fc)
	t.Cleanup(srv.Close)

	org, err := fc.AddOrg(fakecircle.NewOrg{
		Type: fakecircle.TypeCircleCI,
		Name: "closed org",
	})
	assert.NilError(t, err)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccProjectResourceOSSConfig(srv.URL+"/api/v2", org.ID.String(), "closed-source", true),
				ExpectError: regexp.MustCompile(`did not enable open source builds`),
			},
		},
	})
}

// TestAccProjectResourceCreateSettings pins the advanced settings a create
// sends. forks_receive_secret_env_vars decides whether a forked pull request
// can read the project's secrets and CircleCI defaults it to true, so a
// configuration that never mentions it has to be created with it off.
func TestAccProjectResourceCreateSettings(t *testing.T) {
	t.Run("settings the configuration leaves out keep the provider's create defaults", func(t *testing.T) {
		// The fake seeds forks_receive_secret_env_vars on, as CircleCI does,
		// so a create that failed to write false over it would read back true.
		sent := createProjectSettings(t, "create-unset", "", statecheck.ExpectKnownValue(
			"circleci_project.test_project",
			tfjsonpath.New("forks_receive_secret_env_vars"),
			knownvalue.Bool(false),
		))
		assert.Check(t, cmp.DeepEqual(sent, map[string]any{
			"build_fork_prs":                false,
			"disable_ssh":                   false,
			"forks_receive_secret_env_vars": false,
			"set_github_status":             false,
		}))
	})

	t.Run("settings the configuration sets are sent", func(t *testing.T) {
		sent := createProjectSettings(t, "create-set", `
  auto_cancel_builds            = true
  forks_receive_secret_env_vars = true`, statecheck.ExpectKnownValue(
			"circleci_project.test_project",
			tfjsonpath.New("forks_receive_secret_env_vars"),
			knownvalue.Bool(true),
		))
		assert.Check(t, cmp.DeepEqual(sent, map[string]any{
			"autocancel_builds":             true,
			"build_fork_prs":                false,
			"disable_ssh":                   false,
			"forks_receive_secret_env_vars": true,
			"set_github_status":             false,
		}))
	})
}

// createProjectSettings creates a project against a fresh fake and returns the
// advanced settings object the create sent, so that a field the request left
// out can be told apart from one it sent as false.
func createProjectSettings(t *testing.T, name, settings string, checks ...statecheck.StateCheck) map[string]any {
	t.Helper()

	fc := fakecircle.New(fakeProjectToken)
	srv := httptest.NewServer(fc)
	t.Cleanup(srv.Close)

	org, err := fc.AddOrg(fakecircle.NewOrg{
		Type: fakecircle.TypeCircleCI,
		Name: "create settings org",
	})
	assert.NilError(t, err)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:            testAccProjectResourceSettingsConfig(srv.URL+"/api/v2", org.ID.String(), name, settings),
				ConfigStateChecks: checks,
			},
		},
	})

	requests := fc.SettingsRequests()
	assert.Assert(t, cmp.Len(requests, 1))
	return requests[0]
}

func testAccProjectResourceSettingsConfig(host, orgID, name, settings string) string {
	return fmt.Sprintf(`
provider "circleci" {
  host = %[1]q
  key  = %[2]q
}

resource "circleci_project" "test_project" {
  name            = %[3]q
  organization_id = %[4]q%[5]s
}
`, host, fakeProjectToken, name, orgID, settings)
}

func testAccProjectResourceOSSConfig(host, orgID, name string, oss bool) string {
	return fmt.Sprintf(`
provider "circleci" {
  host = %[1]q
  key  = %[2]q
}

resource "circleci_project" "test_project" {
  name            = %[3]q
  organization_id = %[4]q
  oss             = %[5]t
}
`, host, fakeProjectToken, name, orgID, oss)
}

func projectImportSlug(s *terraform.State) (string, error) {
	slug, found := s.RootModule().Resources["circleci_project.test_project"].Primary.Attributes["slug"]
	if !found {
		return "", fmt.Errorf("attribute circleci_project.test_project.slug not found")
	}
	return slug, nil
}

// TestAccProjectResourceUpdateKeepsIdentity covers an in-place settings change
// on a project that other resources reference. The project's identity
// attributes must stay known in the plan, otherwise a dependent whose
// project_slug forces replacement is destroyed and recreated, which loses its
// secret value.
func TestAccProjectResourceUpdateKeepsIdentity(t *testing.T) {
	fc := fakecircle.New(fakeProjectToken)
	srv := httptest.NewServer(fc)
	t.Cleanup(srv.Close)

	org, err := fc.AddOrg(fakecircle.NewOrg{
		Type: fakecircle.TypeCircleCI,
		Name: "identity org",
	})
	assert.NilError(t, err)

	host := srv.URL + "/api/v2"
	orgID := org.ID.String()
	const (
		projectAddr = "circleci_project.test_project"
		envAddr     = "circleci_project_environment_variable.test_env"
		restrAddr   = "circleci_context_restriction.test_restriction"
	)

	identity := []string{
		"id",
		"slug",
		"organization_name",
		"organization_slug",
		"vcs_info_url",
		"vcs_info_provider",
		"vcs_info_default_branch",
	}
	var planChecks []plancheck.PlanCheck
	planChecks = append(planChecks, plancheck.ExpectResourceAction(projectAddr, plancheck.ResourceActionUpdate))
	for _, name := range identity {
		planChecks = append(planChecks, plancheck.ExpectKnownValue(
			projectAddr,
			tfjsonpath.New(name),
			knownvalue.StringRegexp(regexp.MustCompile(`.+`)),
		))
	}
	// The dependent only references the project, so nothing about it changes.
	planChecks = append(planChecks, plancheck.ExpectResourceAction(envAddr, plancheck.ResourceActionNoop))
	// The restriction's value is the project id; replacing it would drop the
	// project's access to the context.
	planChecks = append(planChecks, plancheck.ExpectResourceAction(restrAddr, plancheck.ResourceActionNoop))

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProjectIdentityConfig(host, orgID, "identity-project", "true"),
			},
			{
				Config: testAccProjectIdentityConfig(host, orgID, "identity-project", "false"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: planChecks,
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(projectAddr, tfjsonpath.New("auto_cancel_builds"), knownvalue.Bool(false)),
				},
			},
			{
				Config: testAccProjectIdentityConfig(host, orgID, "identity-project", "false"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func testAccProjectIdentityConfig(host, orgID, name, autoCancel string) string {
	return fmt.Sprintf(`
provider "circleci" {
  host = %[1]q
  key  = %[2]q
}

resource "circleci_project" "test_project" {
  name               = %[3]q
  organization_id    = %[4]q
  auto_cancel_builds = %[5]s
}

resource "circleci_project_environment_variable" "test_env" {
  project_slug = circleci_project.test_project.slug
  name         = "SECRET"
  value        = "s3cret"
}

resource "circleci_context" "test_context" {
  name            = "identity-context"
  organization_id = %[4]q
}

resource "circleci_context_restriction" "test_restriction" {
  context_id = circleci_context.test_context.id
  type       = "project"
  value      = circleci_project.test_project.id
}
`, host, fakeProjectToken, name, orgID, autoCancel)
}

// TestAccProjectResourceUpdateKeepsOmittedSettings covers an in-place change
// to one setting on a configuration that leaves the others out. The settings
// it omits keep their state values in the plan instead of showing as
// (known after apply), and the update writes only the setting that changed.
func TestAccProjectResourceUpdateKeepsOmittedSettings(t *testing.T) {
	fc := fakecircle.New(fakeProjectToken)
	srv := httptest.NewServer(fc)
	t.Cleanup(srv.Close)

	org, err := fc.AddOrg(fakecircle.NewOrg{
		Type: fakecircle.TypeCircleCI,
		Name: "omitted settings org",
	})
	assert.NilError(t, err)

	host := srv.URL + "/api/v2"
	orgID := org.ID.String()
	const projectAddr = "circleci_project.test_project"

	omitted := []string{
		"build_fork_prs",
		"disable_ssh",
		"forks_receive_secret_env_vars",
		"oss",
		"set_github_status",
		"setup_workflows",
		"write_settings_requires_admin",
	}
	planChecks := []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(projectAddr, plancheck.ResourceActionUpdate),
	}
	for _, name := range omitted {
		planChecks = append(planChecks, plancheck.ExpectKnownValue(
			projectAddr,
			tfjsonpath.New(name),
			knownvalue.NotNull(),
		))
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProjectResourceSettingsConfig(host, orgID, "omitted-project", `
  auto_cancel_builds = true`),
			},
			{
				Config: testAccProjectResourceSettingsConfig(host, orgID, "omitted-project", `
  auto_cancel_builds = false`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: planChecks,
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(projectAddr, tfjsonpath.New("auto_cancel_builds"), knownvalue.Bool(false)),
				},
			},
			{
				Config: testAccProjectResourceSettingsConfig(host, orgID, "omitted-project", `
  auto_cancel_builds = false`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})

	t.Run("the update writes only the setting the configuration changed", func(t *testing.T) {
		requests := fc.SettingsRequests()
		assert.Assert(t, cmp.Len(requests, 2))
		assert.Check(t, cmp.DeepEqual(requests[1], map[string]any{
			"autocancel_builds": false,
		}))
	})

	t.Run("the oss feature flag is never written", func(t *testing.T) {
		writes := fc.OSSWrites()
		assert.Check(t, cmp.Equal(writes, 0))
	})
}

// TestAccProjectResourceUnknownOSSKeepsForksUnknown covers oss taken from a
// value Terraform only knows at apply. It may change oss, so an omitted
// forks_receive_secret_env_vars must stay unknown in the plan.
func TestAccProjectResourceUnknownOSSKeepsForksUnknown(t *testing.T) {
	fc := fakecircle.New(fakeProjectToken)
	srv := httptest.NewServer(fc)
	t.Cleanup(srv.Close)

	org, err := fc.AddOrg(fakecircle.NewOrg{
		Type: fakecircle.TypeCircleCI,
		Name: "unknown oss org",
	})
	assert.NilError(t, err)

	host := srv.URL + "/api/v2"
	orgID := org.ID.String()
	const projectAddr = "circleci_project.test_project"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProjectUnknownOSSConfig(host, orgID, "unknown-oss-project", "first"),
			},
			{
				// Changing the input replaces terraform_data, so its output,
				// and with it oss, is unknown until apply.
				Config: testAccProjectUnknownOSSConfig(host, orgID, "unknown-oss-project", "second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(projectAddr, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(projectAddr, tfjsonpath.New("oss")),
						plancheck.ExpectUnknownValue(projectAddr, tfjsonpath.New("forks_receive_secret_env_vars")),
						plancheck.ExpectKnownValue(projectAddr, tfjsonpath.New("disable_ssh"), knownvalue.NotNull()),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(projectAddr, tfjsonpath.New("oss"), knownvalue.Bool(false)),
				},
			},
		},
	})
}

func testAccProjectUnknownOSSConfig(host, orgID, name, trigger string) string {
	return fmt.Sprintf(`
provider "circleci" {
  host = %[1]q
  key  = %[2]q
}

resource "terraform_data" "oss" {
  input            = false
  triggers_replace = [%[5]q]
}

resource "circleci_project" "test_project" {
  name            = %[3]q
  organization_id = %[4]q
  oss             = terraform_data.oss.output
}
`, host, fakeProjectToken, name, orgID, trigger)
}
