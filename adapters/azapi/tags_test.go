package azapi_test

import (
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/azapi"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

const ruleName = "metadata_azapi_tags"

const projectConfig = `
rule "metadata_azapi_tags" {
  enabled  = true
  required = { project = "MyProject" }
}`

func violation(msg string, line, startCol, endCol int) rt.Issue {
	return rt.Issue{Rule: ruleName, Severity: tflint.ERROR, Message: msg, Range: rt.Range(line, startCol, endCol)}
}

func unresolved(msg string, line, startCol, endCol int) rt.Issue {
	return rt.Issue{Rule: ruleName, Severity: tflint.WARNING, Message: msg, Range: rt.Range(line, startCol, endCol)}
}

// The ARM Types below come from the embedded list (schemas/azapi_arm_types.txt):
// resource groups can carry tags in every api-version, subnets in none, and
// diagnostic settings only up to 2016-09-01 (not in the newest, 2021-05-01-preview).
func TestTags(t *testing.T) {
	cases := []struct {
		name string
		main string
		want []rt.Issue
	}{
		{
			name: "top-level tags, correct",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  tags = { project = "MyProject" }
}`,
		},
		{
			name: "top-level tags, wrong value",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  tags = { project = "Other" }
}`,
			want: []rt.Issue{violation(`tag "project" is "Other", expected "MyProject"`, 4, 22, 29)},
		},
		{
			name: "no tags at all",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
}`,
			want: []rt.Issue{violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 31)},
		},
		{
			name: "an ARM Type that can't carry tags is skipped",
			main: `
resource "azapi_resource" "subnet" {
  type = "Microsoft.Network/virtualNetworks/subnets@2024-05-01"
  body = { properties = { addressPrefix = "10.0.0.0/24" } }
}`,
		},
		{
			name: "the ARM Type is compared ignoring case",
			main: `
resource "azapi_resource" "rg" {
  type = "microsoft.resources/RESOURCEGROUPS@2024-03-01"
}`,
			want: []rt.Issue{violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 31)},
		},
		{
			name: "an api-version newer than the list falls back to the newest known one",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2099-01-01"
}`,
			want: []rt.Issue{violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 31)},
		},
		{
			name: "a preview of the newest api-version's date is older than it, so unknown and skipped",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2025-04-01-preview"
}`,
		},
		{
			name: "a preview of a date after the newest api-version falls back to the newest",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2099-01-01-preview"
}`,
			want: []rt.Issue{violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 31)},
		},
		{
			name: "a known api-version without tags is skipped",
			main: `
resource "azapi_resource" "diag" {
  type = "Microsoft.Insights/diagnosticSettings@2021-05-01-preview"
}`,
		},
		{
			name: "an api-version with tags of a type whose newest has none is checked",
			main: `
resource "azapi_resource" "diag" {
  type = "Microsoft.Insights/diagnosticSettings@2016-09-01"
}`,
			want: []rt.Issue{violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 33)},
		},
		{
			name: "a newer api-version falls back to a newest known one without tags",
			main: `
resource "azapi_resource" "diag" {
  type = "Microsoft.Insights/diagnosticSettings@2099-01-01"
}`,
		},
		{
			name: "an unknown ARM Type is skipped",
			main: `
resource "azapi_resource" "x" {
  type = "Microsoft.Nope/things@2024-01-01"
}`,
		},
		{
			name: "body.tags, correct",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  body = {
    tags = { project = "MyProject" }
  }
}`,
		},
		{
			name: "body.tags, wrong value",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  body = {
    tags = { project = "Other" }
  }
}`,
			want: []rt.Issue{violation(`tag "project" is "Other", expected "MyProject"`, 5, 24, 31)},
		},
		{
			name: "body.tags, required key missing",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  body = {
    tags = { owner = "me" }
  }
}`,
			want: []rt.Issue{violation(`missing required tag "project" = "MyProject"`, 5, 12, 28)},
		},
		{
			name: "a body without tags has no tags",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  body = { properties = {} }
}`,
			want: []rt.Issue{violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 31)},
		},
		{
			name: "an unknown body could supply the tags",
			main: `
variable "body" {}

resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  body = var.body
}`,
			want: []rt.Issue{unresolved(`unresolved required tag "project" = "MyProject": tags are not fully known without a plan`, 6, 10, 18)},
		},
		{
			name: "an unresolvable type with tags: the tags are checked",
			main: `
variable "type" {}

resource "azapi_resource" "x" {
  type = var.type
  tags = { project = "Other" }
}`,
			want: []rt.Issue{violation(`tag "project" is "Other", expected "MyProject"`, 6, 22, 29)},
		},
		{
			name: "an unresolvable type with body.tags: the tags are checked",
			main: `
variable "type" {}

resource "azapi_resource" "x" {
  type = var.type
  body = { tags = { project = "MyProject" } }
}`,
		},
		{
			name: "an unresolvable type without tags: every entry is Unresolved",
			main: `
variable "type" {}

resource "azapi_resource" "x" {
  type = var.type
  body = { properties = {} }
}`,
			want: []rt.Issue{unresolved(`unresolved required tag "project" = "MyProject": "type" is not known without a plan, so whether its ARM Type can carry tags is unknown`, 4, 1, 30)},
		},
		{
			name: "a type without an api-version is skipped",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups"
}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// A provider block without default_tags: these cases are about the
			// resource's own tags (see defaults_test.go for Provider Defaults).
			got, err := rt.Run(t, azapi.NewTagsRule(), map[string]string{
				".tflint.hcl":  projectConfig,
				"main.tf":      tc.main,
				"providers.tf": `provider "azapi" {}`,
			})
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			rt.AssertIssues(t, tc.want, got)
		})
	}
}

func TestTagsOnlyChecksAzapiResource(t *testing.T) {
	// azapi_update_resource has no `tags`, so it is neither checked nor excludable.
	got, err := rt.Run(t, azapi.NewTagsRule(), map[string]string{
		".tflint.hcl": projectConfig,
		"main.tf": `
resource "azapi_update_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	rt.AssertIssues(t, nil, got)

	_, err = rt.Run(t, azapi.NewTagsRule(), map[string]string{
		".tflint.hcl": `
rule "metadata_azapi_tags" {
  enabled  = true
  required = { project = "MyProject" }
  exclude  = ["azapi_update_resource"]
}`,
		"main.tf": "",
	})
	const wantErr = `metadata_azapi_tags: "exclude": "azapi_update_resource" is not a Supported Type of this rule`
	if err == nil || err.Error() != wantErr {
		t.Fatalf("want error %q, got %v", wantErr, err)
	}
}

func TestTagsExcludeARMTypes(t *testing.T) {
	const main = `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
}

resource "azapi_resource" "rg_old" {
  type = "Microsoft.Resources/resourceGroups@2021-04-01"
}

resource "azapi_resource" "nsg" {
  type = "Microsoft.Network/networkSecurityGroups@2024-05-01"
}`
	rgMissing := violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 31)
	rgOldMissing := violation(`missing tags: required tag "project" = "MyProject"`, 6, 1, 35)
	nsgMissing := violation(`missing tags: required tag "project" = "MyProject"`, 10, 1, 32)
	cases := []struct {
		name    string
		exclude string
		want    []rt.Issue
	}{
		{
			name:    "without @version, every api-version of the type is skipped",
			exclude: `["Microsoft.Resources/resourceGroups"]`,
			want:    []rt.Issue{nsgMissing},
		},
		{
			name:    "with @version, only that api-version is skipped",
			exclude: `["Microsoft.Resources/resourceGroups@2021-04-01"]`,
			want:    []rt.Issue{rgMissing, nsgMissing},
		},
		{
			name:    "comparison ignores case",
			exclude: `["MICROSOFT.network/NetworkSecurityGroups", "microsoft.resources/resourcegroups@2024-03-01"]`,
			want:    []rt.Issue{rgOldMissing},
		},
		{
			name:    "an empty list skips nothing",
			exclude: `[]`,
			want:    []rt.Issue{rgMissing, rgOldMissing, nsgMissing},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rt.Run(t, azapi.NewTagsRule(), map[string]string{
				".tflint.hcl": `
rule "metadata_azapi_tags" {
  enabled           = true
  required          = { project = "MyProject" }
  exclude_arm_types = ` + tc.exclude + `
}`,
				"main.tf":      main,
				"providers.tf": `provider "azapi" {}`,
			})
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			rt.AssertIssues(t, tc.want, got)
		})
	}
}

func TestTagsExcludeARMTypesConfigErrors(t *testing.T) {
	cases := []struct {
		name    string
		exclude string
		wantErr string
	}{
		{
			name:    "a type with a typo",
			exclude: `["Microsoft.Resources/resourceGroups", "Microsoft.Resources/resourceGrups"]`,
			wantErr: `metadata_azapi_tags: "exclude_arm_types": "Microsoft.Resources/resourceGrups" is not a known ARM Type of this rule`,
		},
		{
			name:    "an api-version that isn't known",
			exclude: `["Microsoft.Resources/resourceGroups@1999-01-01"]`,
			wantErr: `metadata_azapi_tags: "exclude_arm_types": "Microsoft.Resources/resourceGroups@1999-01-01" is not a known ARM Type of this rule`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rt.Run(t, azapi.NewTagsRule(), map[string]string{
				".tflint.hcl": `
rule "metadata_azapi_tags" {
  enabled           = true
  required          = { project = "MyProject" }
  exclude_arm_types = ` + tc.exclude + `
}`,
				"main.tf": `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
}`,
			})
			if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("want error %q, got %v", tc.wantErr, err)
			}
			if len(got) != 0 {
				t.Fatalf("want no issues on a config error, got %v", got)
			}
		})
	}
}

func TestTagsRuleIsOffByDefault(t *testing.T) {
	if azapi.NewTagsRule().Enabled() {
		t.Fatal("metadata_azapi_tags must be disabled by default")
	}
}
