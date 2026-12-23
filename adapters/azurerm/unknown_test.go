package azurerm_test

import (
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/azurerm"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

func unresolved(msg string, line, startCol, endCol int) rt.Issue {
	return rt.Issue{Rule: ruleName, Severity: tflint.WARNING, Message: msg, Range: rt.Range(line, startCol, endCol)}
}

// Values TFLint can't fully evaluate: literal fallback and Unresolved entries (ADR-0002).
func TestTagsUnknownValues(t *testing.T) {
	cases := []struct {
		name   string
		config string
		main   string
		want   []rt.Issue
	}{
		{
			name:   "partially unknown literal map is still checked",
			config: projectConfig,
			main: `
variable "unset" {}
resource "azurerm_resource_group" "rg" {
  tags = { project = "wrong", other = var.unset }
}`,
			want: []rt.Issue{
				violation(`tag "project" is "wrong", expected "MyProject"`, 4, 22, 29),
			},
		},
		{
			name:   "key present, value unknown",
			config: projectConfig,
			main: `
variable "unset" {}
resource "azurerm_resource_group" "rg" {
  tags = { project = var.unset }
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": its value is not known without a plan`, 4, 22, 31),
			},
		},
		{
			name:   "local.X is checked through the local's expression, reported at the reference",
			config: projectConfig,
			main: `
variable "unset" {}
locals {
  tags = { project = "wrong", other = var.unset }
}
resource "azurerm_resource_group" "rg" {
  tags = local.tags
}`,
			want: []rt.Issue{
				violation(`tag "project" is "wrong", expected "MyProject"`, 7, 10, 20),
			},
		},
		{
			name:   "merge(local.X, {...}): later arguments win",
			config: wildcardConfig,
			main: `
variable "unset" {}
locals {
  common = { project = "wrong", other = var.unset }
}
resource "azurerm_resource_group" "rg" {
  tags = merge(local.common, { project = "MyProject" }, { owner = "x" })
}`,
			want: nil,
		},
		{
			name:   "merge(local.X, {...}): wrong value from the literal argument",
			config: projectConfig,
			main: `
variable "unset" {}
locals {
  common = { project = "MyProject", other = var.unset }
}
resource "azurerm_resource_group" "rg" {
  tags = merge(local.common, { project = "wrong" })
}`,
			want: []rt.Issue{
				violation(`tag "project" is "wrong", expected "MyProject"`, 7, 42, 49),
			},
		},
		{
			name:   "merge(local.X, var.y): key absent, but the unknown part could supply it",
			config: wildcardConfig,
			main: `
variable "extra" {}
locals {
  common = { project = "MyProject" }
}
resource "azurerm_resource_group" "rg" {
  tags = merge(local.common, var.extra)
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "owner" (any value): tags are not fully known without a plan`, 7, 10, 40),
			},
		},
		{
			name:   "merge(local.correct, var.unknown): known correct value passes",
			config: projectConfig,
			main: `
variable "unknown" {}
locals {
  correct = { project = "MyProject" }
}
resource "azurerm_resource_group" "rg" {
  tags = merge(local.correct, var.unknown)
}`,
			want: nil,
		},
		{
			name:   "merge(local.X, var.y): wrong known value is still a Violation",
			config: projectConfig,
			main: `
variable "unknown" {}
locals {
  common = { project = "wrong" }
}
resource "azurerm_resource_group" "rg" {
  tags = merge(local.common, var.unknown)
}`,
			want: []rt.Issue{
				violation(`tag "project" is "wrong", expected "MyProject"`, 7, 16, 28),
			},
		},
		{
			// ADR-0002: var.unknown could override it, but overrides are rare.
			name:   "merge({...}, var.y): wrong literal value is still a Violation",
			config: projectConfig,
			main: `
variable "unknown" {}
resource "azurerm_resource_group" "rg" {
  tags = merge({ project = "Wrong" }, var.unknown)
}`,
			want: []rt.Issue{
				violation(`tag "project" is "Wrong", expected "MyProject"`, 4, 28, 35),
			},
		},
		{
			name:   "key absent, metadata fully known",
			config: wildcardConfig,
			main: `
variable "unset" {}
locals {
  common = { project = "MyProject", other = var.unset }
}
resource "azurerm_resource_group" "rg" {
  tags = merge(local.common, { env = "dev" })
}`,
			want: []rt.Issue{
				violation(`missing required tag "owner" (any value)`, 7, 10, 46),
			},
		},
		{
			name:   "fully unknown: an Unresolved issue for each Required Entry",
			config: wildcardConfig,
			main: `
variable "tags" {}
resource "azurerm_resource_group" "rg" {
  tags = var.tags
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "owner" (any value): tags are not fully known without a plan`, 4, 10, 18),
				unresolved(`unresolved required tag "project" = "MyProject": tags are not fully known without a plan`, 4, 10, 18),
			},
		},
		{
			name:   "merge with an expanded argument is unknown",
			config: projectConfig,
			main: `
variable "list" {}
resource "azurerm_resource_group" "rg" {
  tags = merge(var.list...)
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": tags are not fully known without a plan`, 4, 10, 28),
			},
		},
		{
			name:   "nested locals and a cycle between locals",
			config: wildcardConfig,
			main: `
variable "unset" {}
locals {
  a    = merge(local.b, { project = "MyProject" })
  b    = merge(local.a, { other = var.unset })
}
resource "azurerm_resource_group" "rg" {
  tags = local.a
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "owner" (any value): tags are not fully known without a plan`, 8, 10, 17),
			},
		},
		{
			name: "unresolved = \"error\"",
			config: `
rule "metadata_azurerm_tags" {
  enabled    = true
  required   = { project = "MyProject" }
  unresolved = "error"
}`,
			main: `
variable "tags" {}
resource "azurerm_resource_group" "rg" {
  tags = var.tags
}`,
			want: []rt.Issue{{
				Rule: ruleName, Severity: tflint.ERROR,
				Message: `unresolved required tag "project" = "MyProject": tags are not fully known without a plan`,
				Range:   rt.Range(4, 10, 18),
			}},
		},
		{
			name: "unresolved = \"warning\" is independent of severity",
			config: `
rule "metadata_azurerm_tags" {
  enabled    = true
  required   = { project = "MyProject", owner = "*" }
  severity   = "notice"
  unresolved = "warning"
}`,
			main: `
variable "unset" {}
resource "azurerm_resource_group" "rg" {
  tags = { owner = var.unset, project = "wrong", other = var.unset }
}`,
			want: []rt.Issue{{
				Rule: ruleName, Severity: tflint.NOTICE,
				Message: `tag "project" is "wrong", expected "MyProject"`, Range: rt.Range(4, 41, 48),
			}},
		},
		{
			name: "unresolved = \"ignore\" emits nothing",
			config: `
rule "metadata_azurerm_tags" {
  enabled    = true
  required   = { project = "MyProject" }
  unresolved = "ignore"
}`,
			main: `
variable "tags" {}
variable "unset" {}
resource "azurerm_resource_group" "a" {
  tags = var.tags
}
resource "azurerm_resource_group" "b" {
  tags = { project = var.unset }
}`,
			want: nil,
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
