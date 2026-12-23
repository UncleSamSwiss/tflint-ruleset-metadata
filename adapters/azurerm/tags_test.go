package azurerm_test

import (
	"strings"
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/azurerm"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

const ruleName = "metadata_azurerm_tags"

const projectConfig = `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject" }
}`

const wildcardConfig = `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject", owner = "*" }
}`

const dirConfig = `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { "terraform-dir" = "infra" }
}`

func violation(msg string, line, startCol, endCol int) rt.Issue {
	return rt.Issue{Rule: ruleName, Severity: tflint.ERROR, Message: msg, Range: rt.Range(line, startCol, endCol)}
}

func TestTags(t *testing.T) {
	cases := []struct {
		name   string
		config string
		main   string
		want   []rt.Issue
	}{
		{
			name:   "correct tags",
			config: projectConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { project = "MyProject" }
}`,
			want: nil,
		},
		{
			name:   "extra keys are allowed",
			config: projectConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { project = "MyProject", other = "x" }
}`,
			want: nil,
		},
		{
			name:   "tags attribute missing",
			config: projectConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  name = "rg"
}`,
			want: []rt.Issue{
				violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 39),
			},
		},
		{
			name:   "required key missing",
			config: projectConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { owner = "me" }
}`,
			want: []rt.Issue{
				violation(`missing required tag "project" = "MyProject"`, 3, 10, 26),
			},
		},
		{
			name:   "wrong value",
			config: projectConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { project = "Other" }
}`,
			want: []rt.Issue{
				violation(`tag "project" is "Other", expected "MyProject"`, 3, 22, 29),
			},
		},
		{
			name:   "one issue per Required Entry",
			config: wildcardConfig,
			main: `
resource "azurerm_storage_account" "sa" {
}`,
			want: []rt.Issue{
				violation(`missing tags: required tag "owner" (any value)`, 2, 1, 40),
				violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 40),
			},
		},
		{
			name:   "Wildcard Value present",
			config: wildcardConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { project = "MyProject", owner = "someone" }
}`,
			want: nil,
		},
		{
			name:   "Wildcard Value empty",
			config: wildcardConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { project = "MyProject", owner = "" }
}`,
			want: nil,
		},
		{
			name:   "Wildcard Value absent",
			config: wildcardConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { project = "MyProject" }
}`,
			want: []rt.Issue{
				violation(`missing required tag "owner" (any value)`, 3, 10, 35),
			},
		},
		{
			name:   "keys differing only in case are a Violation",
			config: projectConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { Project = "MyProject" }
}`,
			want: []rt.Issue{
				violation(`missing required tag "project" = "MyProject"`, 3, 10, 35),
			},
		},
		{
			name:   "values differing only in case are a Violation",
			config: projectConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { project = "myproject" }
}`,
			want: []rt.Issue{
				violation(`tag "project" is "myproject", expected "MyProject"`, 3, 22, 33),
			},
		},
		{
			name:   "quoted keys",
			config: dirConfig,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { "terraform-dir" = "wrong" }
}`,
			want: []rt.Issue{
				violation(`tag "terraform-dir" is "wrong", expected "infra"`, 3, 30, 37),
			},
		},
		{
			name:   "non-literal map reports a wrong value at the expression",
			config: projectConfig,
			main: `
variable "tags" {
  default = { project = "wrong" }
}
resource "azurerm_resource_group" "rg" {
  tags = var.tags
}`,
			want: []rt.Issue{
				violation(`tag "project" is "wrong", expected "MyProject"`, 6, 10, 18),
			},
		},
		{
			name:   "type that isn't supported is ignored",
			config: projectConfig,
			main: `
resource "azurerm_role_assignment" "ra" {
  scope = "x"
}`,
			want: nil,
		},
		{
			name:   "data sources and module calls are not checked",
			config: projectConfig,
			main: `
data "azurerm_resource_group" "rg" {
  name = "rg"
}
module "m" {
  source = "./m"
}`,
			want: nil,
		},
		{
			name:   "count and for_each are reported once per block",
			config: projectConfig,
			main: `
resource "azurerm_resource_group" "counted" {
  count = 3
}
resource "azurerm_resource_group" "each" {
  for_each = toset(["a", "b"])
  tags     = { project = "x" }
}`,
			want: []rt.Issue{
				violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 44),
				violation(`tag "project" is "x", expected "MyProject"`, 7, 26, 29),
			},
		},
		{
			name: "severity warning applies to Violations",
			config: `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject" }
  severity = "warning"
}`,
			main: `
resource "azurerm_resource_group" "rg" {
}`,
			want: []rt.Issue{{
				Rule: ruleName, Severity: tflint.WARNING,
				Message: `missing tags: required tag "project" = "MyProject"`, Range: rt.Range(2, 1, 39),
			}},
		},
		{
			name: "severity notice applies to Violations",
			config: `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject" }
  severity = "notice"
}`,
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { project = "x" }
}`,
			want: []rt.Issue{{
				Rule: ruleName, Severity: tflint.NOTICE,
				Message: `tag "project" is "x", expected "MyProject"`, Range: rt.Range(3, 22, 25),
			}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rt.Run(t, azurerm.NewTagsRule(), map[string]string{
				".tflint.hcl": tc.config,
				"main.tf":     tc.main,
			})
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			rt.AssertIssues(t, tc.want, got)
		})
	}
}

func TestTagsConfigErrors(t *testing.T) {
	cases := []struct {
		name    string
		config  string
		wantErr string
	}{
		{
			name: "empty required map",
			config: `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = {}
}`,
			wantErr: `metadata_azurerm_tags: "required" must contain at least one entry`,
		},
		{
			name: "enabled without required",
			config: `
rule "metadata_azurerm_tags" {
  enabled = true
}`,
			wantErr: `metadata_azurerm_tags: "required" must contain at least one entry`,
		},
		{
			name: "unknown placeholder",
			config: `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { dir = "x/{{ nope }}" }
}`,
			wantErr: `metadata_azurerm_tags: required entry "dir": unknown placeholder {{ nope }}`,
		},
		{
			name: "invalid severity",
			config: `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject" }
  severity = "fatal"
}`,
			wantErr: `metadata_azurerm_tags: "severity": must be "error", "warning" or "notice", got "fatal"`,
		},
		{
			name: "invalid unresolved",
			config: `
rule "metadata_azurerm_tags" {
  enabled    = true
  required   = { project = "MyProject" }
  unresolved = "notice"
}`,
			wantErr: `metadata_azurerm_tags: "unresolved": must be "warning", "ignore" or "error", got "notice"`,
		},
		{
			name: "exclude naming a type without tags",
			config: `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject" }
  exclude  = ["azurerm_resource_group", "azurerm_role_assignment"]
}`,
			wantErr: `metadata_azurerm_tags: "exclude": "azurerm_role_assignment" is not a Supported Type of this rule`,
		},
		{
			name: "exclude with a typo",
			config: `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject" }
  exclude  = ["azurerm_resource_grup"]
}`,
			wantErr: `metadata_azurerm_tags: "exclude": "azurerm_resource_grup" is not a Supported Type of this rule`,
		},
		{
			name: "exclude_arm_types is only an option of metadata_azapi_tags",
			config: `
rule "metadata_azurerm_tags" {
  enabled           = true
  required          = { project = "MyProject" }
  exclude_arm_types = ["Microsoft.Resources/resourceGroups"]
}`,
			wantErr: `metadata_azurerm_tags: "exclude_arm_types": this rule has no ARM Types`,
		},
		{
			name: "exclude_arm_types is rejected even when empty",
			config: `
rule "metadata_azurerm_tags" {
  enabled           = true
  required          = { project = "MyProject" }
  exclude_arm_types = []
}`,
			wantErr: `metadata_azurerm_tags: "exclude_arm_types": this rule has no ARM Types`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rt.Run(t, azurerm.NewTagsRule(), map[string]string{
				".tflint.hcl": tc.config,
				"main.tf":     `resource "azurerm_resource_group" "rg" {}`,
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
			if len(got) != 0 {
				t.Fatalf("want no issues on a config error, got %v", got)
			}
		})
	}
}

func TestTagsExclude(t *testing.T) {
	got, err := rt.Run(t, azurerm.NewTagsRule(), map[string]string{
		".tflint.hcl": `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject" }
  exclude  = ["azurerm_storage_account"]
}`,
		"main.tf": `
resource "azurerm_storage_account" "excluded" {
}
resource "azurerm_resource_group" "checked" {
}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	rt.AssertIssues(t, []rt.Issue{
		violation(`missing tags: required tag "project" = "MyProject"`, 4, 1, 44),
	}, got)
}

func TestTagsRuleIsOffByDefault(t *testing.T) {
	if azurerm.NewTagsRule().Enabled() {
		t.Fatal("metadata_azurerm_tags must be disabled by default")
	}
}
