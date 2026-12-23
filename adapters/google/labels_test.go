package google_test

import (
	"strings"
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/google"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

const ruleName = "metadata_google_labels"

const projectConfig = `
rule "metadata_google_labels" {
  enabled  = true
  required = { project = "myproject" }
}`

const wildcardConfig = `
rule "metadata_google_labels" {
  enabled  = true
  required = { project = "myproject", owner = "*" }
}`

func violation(msg string, line, startCol, endCol int) rt.Issue {
	return rt.Issue{Rule: ruleName, Severity: tflint.ERROR, Message: msg, Range: rt.Range(line, startCol, endCol)}
}

func unresolved(msg string, line, startCol, endCol int) rt.Issue {
	return rt.Issue{Rule: ruleName, Severity: tflint.WARNING, Message: msg, Range: rt.Range(line, startCol, endCol)}
}

// testCase is a rule test with the provider blocks in their own file, as in most real
// modules.
type testCase struct {
	name      string
	plugin    string // body of the plugin "metadata" block
	config    string
	providers string
	main      string
	want      []rt.Issue
}

// noDefaults are provider blocks without default_labels, for cases about the
// resource's own labels.
const noDefaults = `
provider "google" {}
provider "google-beta" {}`

func runCases(t *testing.T, cases []testCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rule := google.NewLabelsRule()
			rt.ApplyPluginConfig(t, core.NewRuleSet("test", rule), tc.plugin)
			files := map[string]string{".tflint.hcl": tc.config, "main.tf": tc.main}
			if tc.providers != "" {
				files["providers.tf"] = tc.providers
			}
			got, err := rt.Run(t, rule, files)
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			rt.AssertIssues(t, tc.want, got)
		})
	}
}

func TestLabels(t *testing.T) {
	runCases(t, []testCase{
		{
			name:      "labels attribute missing",
			config:    projectConfig,
			providers: noDefaults,
			main: `
resource "google_storage_bucket" "b" {
  name = "b"
}`,
			want: []rt.Issue{
				violation(`missing labels: required label "project" = "myproject"`, 2, 1, 37),
			},
		},
		{
			name:      "correct labels",
			config:    projectConfig,
			providers: noDefaults,
			main: `
resource "google_storage_bucket" "b" {
  labels = { project = "myproject" }
}`,
		},
		{
			name:      "wrong value",
			config:    projectConfig,
			providers: noDefaults,
			main: `
resource "google_storage_bucket" "b" {
  labels = { project = "other" }
}`,
			want: []rt.Issue{
				violation(`label "project" is "other", expected "myproject"`, 3, 24, 31),
			},
		},
		{
			name:      "computed effective_labels and terraform_labels are never read",
			config:    projectConfig,
			providers: noDefaults,
			main: `
resource "google_storage_bucket" "b" {
  labels           = { other = "x" }
  effective_labels = { project = "myproject" }
  terraform_labels = { project = "myproject" }
}`,
			want: []rt.Issue{
				violation(`missing required label "project" = "myproject"`, 3, 22, 37),
			},
		},
		{
			name:      "Wildcard Value absent",
			config:    wildcardConfig,
			providers: noDefaults,
			main: `
resource "google_storage_bucket" "b" {
  labels = { project = "myproject" }
}`,
			want: []rt.Issue{
				violation(`missing required label "owner" (any value)`, 3, 12, 37),
			},
		},
		{
			name:      "a google-beta-only type is a Supported Type",
			config:    projectConfig,
			providers: noDefaults,
			main: `
resource "google_api_gateway_api" "a" {
  provider = google-beta
  labels   = { other = "x" }
}`,
			want: []rt.Issue{
				violation(`missing required label "project" = "myproject"`, 4, 14, 29),
			},
		},
		{
			name:      "labels block is not a Supported Type",
			config:    projectConfig,
			providers: noDefaults,
			main: `
resource "google_deployment_manager_deployment" "d" {
  name = "d"
}`,
		},
		{
			name:      "type without labels is ignored",
			config:    projectConfig,
			providers: noDefaults,
			main: `
resource "google_project_iam_member" "m" {
  role = "roles/viewer"
}`,
		},
	})
}

func TestLabelsUnknownValues(t *testing.T) {
	runCases(t, []testCase{
		{
			name:      "whole map unknown",
			config:    projectConfig,
			providers: noDefaults,
			main: `
variable "labels" {}
resource "google_storage_bucket" "b" {
  labels = var.labels
}`,
			want: []rt.Issue{
				unresolved(`unresolved required label "project" = "myproject": labels are not fully known without a plan`, 4, 12, 22),
			},
		},
	})
}

func TestLabelsConfigErrors(t *testing.T) {
	for _, tc := range []struct {
		name, exclude, want string
	}{
		{
			name:    "exclude naming a type with a labels block",
			exclude: "google_deployment_manager_deployment",
			want:    `metadata_google_labels: "exclude": "google_deployment_manager_deployment" is not a Supported Type of this rule`,
		},
		{
			name:    "exclude naming a type of another provider",
			exclude: "aws_s3_bucket",
			want:    `metadata_google_labels: "exclude": "aws_s3_bucket" is not a Supported Type of this rule`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := rt.Run(t, google.NewLabelsRule(), map[string]string{
				".tflint.hcl": `
rule "metadata_google_labels" {
  enabled  = true
  required = { project = "myproject" }
  exclude  = ["` + tc.exclude + `"]
}`,
				"main.tf": `provider "google" {}`,
			})
			if err == nil || err.Error() != tc.want {
				t.Fatalf("want error %q, got %v", tc.want, err)
			}
		})
	}
}

func TestLabelsExclude(t *testing.T) {
	runCases(t, []testCase{{
		name: "excluded type is skipped, others are checked",
		config: `
rule "metadata_google_labels" {
  enabled  = true
  required = { project = "myproject" }
  exclude  = ["google_storage_bucket"]
}`,
		providers: noDefaults,
		main: `
resource "google_storage_bucket" "b" {
}
resource "google_compute_instance" "i" {
}`,
		want: []rt.Issue{
			violation(`missing labels: required label "project" = "myproject"`, 4, 1, 39),
		},
	}})
}

func TestLabelsRuleIsOffByDefault(t *testing.T) {
	rule := google.NewLabelsRule()
	if rule.Enabled() {
		t.Error("want the rule disabled by default")
	}
	if rule.Name() != ruleName {
		t.Errorf("want name %s, got %s", ruleName, rule.Name())
	}
	if !strings.HasSuffix(rule.Link(), "#"+ruleName) {
		t.Errorf("want a README link, got %s", rule.Link())
	}
}
