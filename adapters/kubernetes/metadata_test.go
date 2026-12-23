package kubernetes_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/kubernetes"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

// kind is one of the two rules. Both get the same test cases: in the fixtures and
// configs, FIELD___ becomes the metadata attribute, padded to 11 characters
// ("annotations", "labels     ") so that columns are the same for both rules, and
// RULE becomes the rule name. In expected messages, KIND becomes the singular
// ("annotation", "label") and FIELD the attribute name.
type kind struct {
	rule     string
	field    string
	singular string
	newRule  func() *core.Rule
}

var kinds = []kind{
	{"metadata_kubernetes_annotations", "annotations", "annotation", kubernetes.NewAnnotationsRule},
	{"metadata_kubernetes_labels", "labels", "label", kubernetes.NewLabelsRule},
}

func (k kind) fixture(s string) string {
	s = strings.ReplaceAll(s, "FIELD___", k.field+strings.Repeat(" ", len("annotations")-len(k.field)))
	return strings.ReplaceAll(s, "RULE", k.rule)
}

func (k kind) message(s string) string {
	s = strings.ReplaceAll(s, "KIND", k.singular)
	return strings.ReplaceAll(s, "FIELD", k.field)
}

type want struct {
	unresolved          bool
	msg                 string
	line, start, endCol int
}

func (k kind) issues(ws []want) []rt.Issue {
	var out []rt.Issue
	for _, w := range ws {
		sev := tflint.ERROR
		if w.unresolved {
			sev = tflint.WARNING
		}
		out = append(out, rt.Issue{Rule: k.rule, Severity: sev, Message: k.message(w.msg), Range: rt.Range(w.line, w.start, w.endCol)})
	}
	return out
}

const projectConfig = `
rule "RULE" {
  enabled  = true
  required = { project = "MyProject" }
}`

const wildcardConfig = `
rule "RULE" {
  enabled  = true
  required = { project = "MyProject", owner = "*" }
}`

type testCase struct {
	name   string
	config string
	main   string
	want   []want
}

func runCases(t *testing.T, cases []testCase) {
	t.Helper()
	for _, k := range kinds {
		for _, tc := range cases {
			t.Run(k.rule+"/"+tc.name, func(t *testing.T) {
				got, err := rt.Run(t, k.newRule(), map[string]string{
					".tflint.hcl": k.fixture(tc.config),
					"main.tf":     k.fixture(tc.main),
				})
				if err != nil {
					t.Fatalf("unexpected error: %s", err)
				}
				rt.AssertIssues(t, k.issues(tc.want), got)
			})
		}
	}
}

func TestMetadataBlock(t *testing.T) {
	runCases(t, []testCase{
		{
			name:   "correct",
			config: projectConfig,
			main: `
resource "kubernetes_namespace_v1" "ns" {
  metadata {
    name        = "ns"
    FIELD___ = { project = "MyProject", other = "x" }
  }
}`,
		},
		{
			name:   "metadata block missing",
			config: projectConfig,
			main: `
resource "kubernetes_namespace_v1" "ns" {
}`,
			want: []want{{false, `missing metadata.FIELD: required KIND "project" = "MyProject"`, 2, 1, 40}},
		},
		{
			name:   "metadata attribute missing",
			config: projectConfig,
			main: `
resource "kubernetes_namespace_v1" "ns" {
  metadata {
    name = "ns"
  }
}`,
			want: []want{{false, `missing metadata.FIELD: required KIND "project" = "MyProject"`, 2, 1, 40}},
		},
		{
			name:   "required key missing",
			config: projectConfig,
			main: `
resource "kubernetes_namespace_v1" "ns" {
  metadata {
    FIELD___ = { owner = "me" }
  }
}`,
			want: []want{{false, `missing required KIND "project" = "MyProject"`, 4, 19, 35}},
		},
		{
			name:   "wrong value",
			config: projectConfig,
			main: `
resource "kubernetes_namespace_v1" "ns" {
  metadata {
    FIELD___ = { project = "Other" }
  }
}`,
			want: []want{{false, `KIND "project" is "Other", expected "MyProject"`, 4, 31, 38}},
		},
		{
			name:   "local.X and merge()",
			config: wildcardConfig,
			main: `
variable "unset" {}
locals {
  common = { project = "MyProject", other = var.unset }
}
resource "kubernetes_namespace_v1" "ok" {
  metadata {
    FIELD___ = merge(local.common, { owner = "x" })
  }
}
resource "kubernetes_namespace_v1" "wrong" {
  metadata {
    FIELD___ = merge(local.common, { project = "wrong" })
  }
}
resource "kubernetes_namespace_v1" "local" {
  metadata {
    FIELD___ = local.common
  }
}`,
			want: []want{
				{false, `KIND "project" is "wrong", expected "MyProject"`, 13, 51, 58},
				{false, `missing required KIND "owner" (any value)`, 13, 19, 61},
				{false, `missing required KIND "owner" (any value)`, 18, 19, 31},
			},
		},
		{
			name:   "Unresolved",
			config: wildcardConfig,
			main: `
variable "unset" {}
variable "extra" {}
resource "kubernetes_namespace_v1" "value" {
  metadata {
    FIELD___ = { project = var.unset, owner = "x" }
  }
}
resource "kubernetes_namespace_v1" "merged" {
  metadata {
    FIELD___ = merge({ project = "MyProject" }, var.extra)
  }
}`,
			want: []want{
				{true, `unresolved required KIND "project" = "MyProject": its value is not known without a plan`, 6, 31, 40},
				{true, `unresolved required KIND "owner" (any value): metadata.FIELD are not fully known without a plan`, 11, 19, 62},
			},
		},
		{
			name:   "only top-level metadata is checked, not pod templates",
			config: projectConfig,
			main: `
resource "kubernetes_deployment_v1" "d" {
  metadata {
    FIELD___ = { project = "MyProject" }
  }
  spec {
    template {
      metadata {
        FIELD___ = { project = "wrong" }
      }
    }
  }
}`,
		},
		{
			name:   "types that manage metadata of other objects are not checked",
			config: projectConfig,
			main: `
resource "kubernetes_labels" "l" {
  metadata {
    name = "x"
  }
  labels = { project = "wrong" }
}
resource "kubernetes_annotations" "a" {
  metadata {
    name = "x"
  }
  annotations = { project = "wrong" }
}
resource "kubernetes_config_map_v1_data" "d" {
  metadata {
    name = "x"
  }
  data = {}
}`,
		},
	})
}

func TestManifest(t *testing.T) {
	runCases(t, []testCase{
		{
			name:   "literal manifest",
			config: wildcardConfig,
			main: `
resource "kubernetes_manifest" "ok" {
  manifest = {
    apiVersion = "v1"
    kind       = "ConfigMap"
    metadata = {
      name        = "ok"
      FIELD___ = { project = "MyProject", owner = "" }
    }
  }
}
resource "kubernetes_manifest" "wrong" {
  manifest = {
    metadata = {
      FIELD___ = { project = "Other" }
    }
  }
}`,
			want: []want{
				{false, `KIND "project" is "Other", expected "MyProject"`, 15, 33, 40},
				{false, `missing required KIND "owner" (any value)`, 15, 21, 42},
			},
		},
		{
			name:   "manifest attribute missing",
			config: projectConfig,
			main: `
resource "kubernetes_manifest" "m" {
}`,
			want: []want{{false, `missing metadata.FIELD: required KIND "project" = "MyProject"`, 2, 1, 35}},
		},
		{
			name:   "metadata that isn't a map is one Violation",
			config: wildcardConfig,
			main: `
resource "kubernetes_manifest" "m" {
  manifest = { metadata = "m" }
}`,
			want: []want{{false, `"metadata" must be a map, got string`, 3, 27, 30}},
		},
		{
			name:   "metadata without the attribute",
			config: projectConfig,
			main: `
resource "kubernetes_manifest" "m" {
  manifest = {
    metadata = { name = "m" }
  }
}`,
			want: []want{{false, `missing required KIND "project" = "MyProject"`, 4, 16, 30}},
		},
		{
			name:   "merge() inside metadata",
			config: wildcardConfig,
			main: `
variable "unset" {}
variable "extra" {}
locals {
  common = { project = "MyProject", other = var.unset }
}
resource "kubernetes_manifest" "ok" {
  manifest = {
    kind = var.unset
    metadata = merge({ name = var.unset }, { FIELD___ = merge(local.common, { owner = "x" }) })
  }
}
resource "kubernetes_manifest" "wrong" {
  manifest = {
    metadata = {
      name     = var.unset
      FIELD___ = merge(local.common, { project = "wrong" })
    }
  }
}
resource "kubernetes_manifest" "known_followed_by_unknown" {
  manifest = {
    metadata = merge({ name = "x", FIELD___ = local.common }, var.extra)
  }
}
resource "kubernetes_manifest" "unresolved" {
  manifest = {
    metadata = merge({ name = "x" }, var.extra)
  }
}`,
			want: []want{
				{false, `KIND "project" is "wrong", expected "MyProject"`, 17, 53, 60},
				{false, `missing required KIND "owner" (any value)`, 17, 21, 63},
				// ADR-0002: var.extra could replace FIELD (merge() is shallow), so the
				// absent key is Unresolved; the known, correct "project" passes.
				{true, `unresolved required KIND "owner" (any value): metadata.FIELD are not fully known without a plan`, 23, 50, 62},
				// Only the unknown argument could supply the attribute.
				{true, `unresolved required KIND "owner" (any value): metadata.FIELD are not fully known without a plan`, 28, 16, 48},
				{true, `unresolved required KIND "project" = "MyProject": metadata.FIELD are not fully known without a plan`, 28, 16, 48},
			},
		},
		{
			name:   "fully dynamic manifest is Unresolved",
			config: wildcardConfig,
			main: `
variable "json" {}
resource "kubernetes_manifest" "m" {
  manifest = jsondecode(var.json)
}`,
			want: []want{
				{true, `unresolved required KIND "owner" (any value): metadata.FIELD are not fully known without a plan`, 4, 14, 34},
				{true, `unresolved required KIND "project" = "MyProject": metadata.FIELD are not fully known without a plan`, 4, 14, 34},
			},
		},
	})
}

func TestModuleDir(t *testing.T) {
	base := t.TempDir()
	module := filepath.Join(base, "apps", "web")
	for _, k := range kinds {
		t.Run(k.rule, func(t *testing.T) {
			rule := k.newRule().WithModuleLocator(func(tflint.Runner, string) (string, error) { return module, nil })
			got, err := rt.Run(t, rule, map[string]string{
				".tflint.hcl": k.fixture(`
rule "RULE" {
  enabled  = true
  required = { dir = "{{ module_dir }}" }
  base_dir = "` + filepath.ToSlash(base) + `"
}`),
				"main.tf": k.fixture(`
resource "kubernetes_namespace_v1" "ok" {
  metadata {
    FIELD___ = { dir = "apps/web" }
  }
}
resource "kubernetes_manifest" "wrong" {
  manifest = {
    metadata = {
      FIELD___ = { dir = "apps" }
    }
  }
}`),
			})
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			rt.AssertIssues(t, k.issues([]want{{false, `KIND "dir" is "apps", expected "apps/web"`, 10, 29, 35}}), got)
		})
	}
}

func TestExclude(t *testing.T) {
	runCases(t, []testCase{{
		name: "excluded types are not checked",
		config: `
rule "RULE" {
  enabled  = true
  required = { project = "MyProject" }
  exclude  = ["kubernetes_manifest"]
}`,
		main: `
resource "kubernetes_manifest" "excluded" {
}
resource "kubernetes_namespace_v1" "checked" {
}`,
		want: []want{{false, `missing metadata.FIELD: required KIND "project" = "MyProject"`, 4, 1, 45}},
	}})

	for _, k := range kinds {
		t.Run(k.rule+"/exclude naming a type that isn't Supported", func(t *testing.T) {
			_, err := rt.Run(t, k.newRule(), map[string]string{
				".tflint.hcl": k.fixture(`
rule "RULE" {
  enabled  = true
  required = { project = "MyProject" }
  exclude  = ["kubernetes_labels"]
}`),
				"main.tf": `resource "kubernetes_namespace_v1" "ns" {}`,
			})
			want := k.rule + `: "exclude": "kubernetes_labels" is not a Supported Type of this rule`
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want error containing %q, got %v", want, err)
			}
		})
	}
}

func TestRulesAreOffByDefault(t *testing.T) {
	for _, k := range kinds {
		if r := k.newRule(); r.Enabled() || r.Name() != k.rule {
			t.Errorf("%s: want a disabled rule named %s, got enabled=%v name=%s", k.rule, k.rule, r.Enabled(), r.Name())
		}
	}
}
