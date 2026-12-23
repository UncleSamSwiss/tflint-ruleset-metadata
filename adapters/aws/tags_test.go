package aws_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/aws"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

const ruleName = "metadata_aws_tags"

const projectConfig = `
rule "metadata_aws_tags" {
  enabled  = true
  required = { project = "MyProject" }
}`

const wildcardConfig = `
rule "metadata_aws_tags" {
  enabled  = true
  required = { project = "MyProject", owner = "*" }
}`

func violation(msg string, line, startCol, endCol int) rt.Issue {
	return rt.Issue{Rule: ruleName, Severity: tflint.ERROR, Message: msg, Range: rt.Range(line, startCol, endCol)}
}

func unresolved(msg string, line, startCol, endCol int) rt.Issue {
	return rt.Issue{Rule: ruleName, Severity: tflint.WARNING, Message: msg, Range: rt.Range(line, startCol, endCol)}
}

type testCase struct {
	name   string
	config string
	main   string
	want   []rt.Issue
}

func runCases(t *testing.T, rule func() *core.Rule, cases []testCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// A provider block without default_tags: these cases are about the
			// resource's own tags (see defaults_test.go for Provider Defaults).
			got, err := rt.Run(t, rule(), map[string]string{
				".tflint.hcl":  tc.config,
				"main.tf":      tc.main,
				"providers.tf": `provider "aws" {}`,
			})
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			rt.AssertIssues(t, tc.want, got)
		})
	}
}

func TestTags(t *testing.T) {
	runCases(t, aws.NewTagsRule, []testCase{
		{
			name:   "tags attribute missing",
			config: projectConfig,
			main: `
resource "aws_s3_bucket" "b" {
  bucket = "b"
}`,
			want: []rt.Issue{
				violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 29),
			},
		},
		{
			name:   "correct tags",
			config: projectConfig,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { project = "MyProject", other = "x" }
}`,
		},
		{
			name:   "wrong value",
			config: projectConfig,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { project = "Other" }
}`,
			want: []rt.Issue{
				violation(`tag "project" is "Other", expected "MyProject"`, 3, 22, 29),
			},
		},
		{
			name:   "computed tags_all is never read",
			config: projectConfig,
			main: `
resource "aws_s3_bucket" "b" {
  tags_all = { project = "MyProject" }
}`,
			want: []rt.Issue{
				violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 29),
			},
		},
		{
			name:   "Wildcard Value present",
			config: wildcardConfig,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { project = "MyProject", owner = "someone" }
}`,
		},
		{
			name:   "Wildcard Value absent",
			config: wildcardConfig,
			main: `
resource "aws_s3_bucket" "b" {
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
resource "aws_s3_bucket" "b" {
  tags = { Project = "MyProject" }
}`,
			want: []rt.Issue{
				violation(`missing required tag "project" = "MyProject"`, 3, 10, 35),
			},
		},
		{
			name:   "list-shaped tags are not a Supported Type",
			config: projectConfig,
			main: `
resource "aws_autoscaling_group" "asg" {
  tag {
    key                 = "project"
    value               = "Other"
    propagate_at_launch = true
  }
}`,
		},
		{
			name:   "type without tags is ignored",
			config: projectConfig,
			main: `
resource "aws_iam_role_policy_attachment" "a" {
  role = "r"
}`,
		},
	})
}

func TestTagsUnknownValues(t *testing.T) {
	runCases(t, aws.NewTagsRule, []testCase{
		{
			name:   "key present, value unknown",
			config: projectConfig,
			main: `
variable "unset" {}
resource "aws_s3_bucket" "b" {
  tags = { project = var.unset }
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": its value is not known without a plan`, 4, 22, 31),
			},
		},
		{
			name:   "whole map unknown",
			config: projectConfig,
			main: `
variable "unset" {}
resource "aws_s3_bucket" "b" {
  tags = var.unset
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": tags are not fully known without a plan`, 4, 10, 19),
			},
		},
		{
			name:   "merge with an unknown argument: known keys still checked",
			config: wildcardConfig,
			main: `
variable "unset" {}
resource "aws_s3_bucket" "b" {
  tags = merge(var.unset, { project = "Other" })
}`,
			want: []rt.Issue{
				violation(`tag "project" is "Other", expected "MyProject"`, 4, 39, 46),
				unresolved(`unresolved required tag "owner" (any value): tags are not fully known without a plan`, 4, 10, 49),
			},
		},
	})
}

func TestTagsModuleDirPlaceholder(t *testing.T) {
	// A real temp dir, so base_dir is absolute on every OS.
	base := filepath.ToSlash(t.TempDir())
	module := filepath.Join(base, "apps", "web")
	config := `
rule "metadata_aws_tags" {
  enabled  = true
  base_dir = "` + base + `"
  required = { dir = "{{ module_dir }}" }
}`
	rule := func() *core.Rule {
		return aws.NewTagsRule().WithModuleLocator(func(tflint.Runner, string) (string, error) { return module, nil })
	}
	runCases(t, rule, []testCase{
		{
			name:   "correct",
			config: config,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { dir = "apps/web" }
}`,
		},
		{
			name:   "wrong",
			config: config,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { dir = "apps" }
}`,
			want: []rt.Issue{
				violation(`tag "dir" is "apps", expected "apps/web"`, 3, 18, 24),
			},
		},
	})
}

func TestTagsExclude(t *testing.T) {
	runCases(t, aws.NewTagsRule, []testCase{{
		name: "excluded type is skipped, others are checked",
		config: `
rule "metadata_aws_tags" {
  enabled  = true
  required = { project = "MyProject" }
  exclude  = ["aws_instance"]
}`,
		main: `
resource "aws_instance" "excluded" {
}
resource "aws_s3_bucket" "checked" {
}`,
		want: []rt.Issue{
			violation(`missing tags: required tag "project" = "MyProject"`, 4, 1, 35),
		},
	}})
}

func TestTagsConfigErrors(t *testing.T) {
	cases := []struct {
		name    string
		exclude string
		wantErr string
	}{
		{
			name:    "exclude naming a type with list-shaped tags",
			exclude: `["aws_s3_bucket", "aws_autoscaling_group"]`,
			wantErr: `metadata_aws_tags: "exclude": "aws_autoscaling_group" is not a Supported Type of this rule`,
		},
		{
			name:    "exclude naming a type of another provider",
			exclude: `["azurerm_resource_group"]`,
			wantErr: `metadata_aws_tags: "exclude": "azurerm_resource_group" is not a Supported Type of this rule`,
		},
		{
			name:    "exclude with a typo",
			exclude: `["aws_s3_buckett"]`,
			wantErr: `metadata_aws_tags: "exclude": "aws_s3_buckett" is not a Supported Type of this rule`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rt.Run(t, aws.NewTagsRule(), map[string]string{
				".tflint.hcl": `
rule "metadata_aws_tags" {
  enabled  = true
  required = { project = "MyProject" }
  exclude  = ` + tc.exclude + `
}`,
				"main.tf": `resource "aws_s3_bucket" "b" {}`,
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

func TestTagsRuleIsOffByDefault(t *testing.T) {
	if aws.NewTagsRule().Enabled() {
		t.Fatal("metadata_aws_tags must be disabled by default")
	}
}
