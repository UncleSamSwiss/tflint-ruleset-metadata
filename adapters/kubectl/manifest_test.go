package kubectl_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/kubectl"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

// kind is one of the two kubectl rules. Every case runs against both: the YAML is
// written with a {{field}} placeholder for "annotations" / "labels", and messages
// with {{kind}} for "annotation" / "label".
type kind struct {
	rule     string
	field    string
	singular string
	newRule  func() *core.Rule
}

var kinds = []kind{
	{"metadata_kubectl_annotations", "annotations", "annotation", kubectl.NewAnnotationsRule},
	{"metadata_kubectl_labels", "labels", "label", kubectl.NewLabelsRule},
}

func (k kind) expand(s string) string {
	// In HCL, the field name is padded so that columns are the same for both kinds.
	return strings.NewReplacer("{{field}} = ", fmt.Sprintf("%-11s = ", k.field), "{{field}}", k.field, "{{kind}}", k.singular, "{{rule}}", k.rule).Replace(s)
}

// issue is an expected issue; Message may use the {{kind}} and {{field}} placeholders.
type issue struct {
	severity         tflint.Severity
	msg              string
	line, start, end int
	endLine          int // 0: same as line
}

func violation(msg string, line, start, end int) issue {
	return issue{severity: tflint.ERROR, msg: msg, line: line, start: start, end: end}
}

func unresolved(msg string, line, start, end int) issue {
	return issue{severity: tflint.WARNING, msg: msg, line: line, start: start, end: end}
}

// spanning makes an issue's range end on another line.
func (i issue) spanning(endLine int) issue {
	i.endLine = endLine
	return i
}

type testCase struct {
	name string
	// config is the rule block body; the rule name is added.
	config string
	main   string
	want   []issue
}

const projectConfig = `required = { "example.com/project" = "MyProject" }`

func runCases(t *testing.T, cases []testCase, newRule func(k kind) *core.Rule) {
	t.Helper()
	for _, k := range kinds {
		for _, tc := range cases {
			t.Run(k.rule+"/"+tc.name, func(t *testing.T) {
				config := k.expand("rule \"{{rule}}\" {\n  enabled = true\n  " + tc.config + "\n}")
				got, err := rt.Run(t, newRule(k), map[string]string{"main.tf": k.expand(tc.main), ".tflint.hcl": config})
				if err != nil {
					t.Fatal(err)
				}
				want := make([]rt.Issue, 0, len(tc.want))
				for _, w := range tc.want {
					rng := rt.Range(w.line, w.start, w.end)
					if w.endLine != 0 {
						rng.End.Line = w.endLine
					}
					want = append(want, rt.Issue{Rule: k.rule, Severity: w.severity, Message: k.expand(w.msg), Range: rng})
				}
				rt.AssertIssues(t, want, got)
			})
		}
	}
}

func TestManifest(t *testing.T) {
	runCases(t, []testCase{
		{
			name:   "heredoc YAML, correct",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    apiVersion: v1
    kind: ConfigMap
    metadata:
      name: cm
      {{field}}:
        example.com/project: MyProject
  YAML
}`,
		},
		{
			name:   "heredoc YAML, wrong value",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    metadata:
      {{field}}:
        example.com/project: Other
  YAML
}`,
			want: []issue{
				violation(`{{kind}} "example.com/project" is "Other", expected "MyProject"`, 3, 15, 7).spanning(7),
			},
		},
		{
			name:   "heredoc YAML, metadata missing",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    kind: ConfigMap
  YAML
}`,
			want: []issue{
				violation(`missing required {{kind}} "example.com/project" = "MyProject"`, 3, 15, 7).spanning(5),
			},
		},
		{
			name:   "heredoc YAML, key missing",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    metadata:
      {{field}}:
        other: x
  YAML
}`,
			want: []issue{
				violation(`missing required {{kind}} "example.com/project" = "MyProject"`, 3, 15, 7).spanning(7),
			},
		},
		{
			name:   "yaml_body missing",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
}`,
			want: []issue{
				violation(`missing metadata.{{field}}: required {{kind}} "example.com/project" = "MyProject"`, 2, 1, 33),
			},
		},
		{
			name:   "yamlencode, fully known, correct",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = yamlencode({
    kind     = "ConfigMap"
    metadata = { name = "cm", {{field}} = { "example.com/project" = "MyProject" } }
  })
}`,
		},
		{
			name:   "yamlencode, fully known, wrong value reported at the value",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = yamlencode({
    metadata = { {{field}} = { "example.com/project" = "Other" } }
  })
}`,
			want: []issue{
				violation(`{{kind}} "example.com/project" is "Other", expected "MyProject"`, 4, 58, 65),
			},
		},
		{
			name:   "yamlencode, fully known, metadata missing",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = yamlencode({ kind = "ConfigMap" })
}`,
			want: []issue{
				violation(`missing required {{kind}} "example.com/project" = "MyProject"`, 3, 26, 48),
			},
		},
		{
			name:   "yamlencode with one unknown field is still checked per entry",
			config: `required = { "example.com/project" = "MyProject", "example.com/env" = "*", "example.com/owner" = "me" }`,
			main: `
variable "unset" {}
resource "kubectl_manifest" "cm" {
  yaml_body = yamlencode({
    metadata = {
      name = var.unset
      {{field}} = { "example.com/project" = "Other", "example.com/env" = var.unset }
    }
  })
}`,
			want: []issue{
				violation(`{{kind}} "example.com/project" is "Other", expected "MyProject"`, 7, 47, 54),
				violation(`missing required {{kind}} "example.com/owner" = "me"`, 7, 21, 87),
			},
		},
		{
			name:   "yamlencode with unknown value of a required key",
			config: projectConfig,
			main: `
variable "unset" {}
resource "kubectl_manifest" "cm" {
  yaml_body = yamlencode({
    metadata = { {{field}} = { "example.com/project" = var.unset } }
  })
}`,
			want: []issue{
				unresolved(`unresolved required {{kind}} "example.com/project" = "MyProject": its value is not known without a plan`, 5, 58, 67),
			},
		},
		{
			name:   "yamlencode, unknown merge argument could replace the field",
			config: `required = { "example.com/project" = "MyProject", "example.com/owner" = "*" }`,
			main: `
variable "extra" {}
resource "kubectl_manifest" "cm" {
  yaml_body = yamlencode({
    metadata = merge({ {{field}} = { "example.com/project" = "MyProject" } }, var.extra)
  })
}`,
			want: []issue{
				unresolved(`unresolved required {{kind}} "example.com/owner" (any value): metadata.{{field}} are not fully known without a plan`, 5, 38, 77),
			},
		},
		{
			name:   "yamlencode, field that isn't a map is one Violation",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = yamlencode({
    metadata = { {{field}} = "x" }
  })
}`,
			want: []issue{
				violation(`"metadata.{{field}}" must be a map, got string`, 4, 32, 35),
			},
		},
		{
			name:   "unknown yaml_body that isn't yamlencode",
			config: projectConfig,
			main: `
variable "unset" {}
resource "kubectl_manifest" "cm" {
  yaml_body = var.unset
}`,
			want: []issue{
				unresolved(`unresolved required {{kind}} "example.com/project" = "MyProject": metadata.{{field}} are not fully known without a plan`, 4, 15, 24),
			},
		},
	}, func(k kind) *core.Rule { return k.newRule() })
}

// Both kubectl providers (alekc/kubectl, gavinbunney/kubectl) name their resource
// kubectl_manifest, so that one Supported Type covers both.
func TestSupportedTypes(t *testing.T) {
	for _, a := range []core.Adapter{kubectl.AnnotationsAdapter(), kubectl.LabelsAdapter()} {
		if got := a.SupportedTypes(); len(got) != 1 || got[0] != "kubectl_manifest" {
			t.Errorf("%s: SupportedTypes() = %v, want [kubectl_manifest]", a.RuleName(), got)
		}
	}
}

func TestManifestOther(t *testing.T) {
	runCases(t, []testCase{
		{
			name:   "other resource types are ignored",
			config: projectConfig,
			main: `
resource "kubernetes_manifest" "m" {
  yaml_body = "kind: ConfigMap"
}`,
		},
		{
			name:   "exclude",
			config: "exclude = [\"kubectl_manifest\"]\n  " + projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = "kind: ConfigMap"
}`,
		},
		{
			name:   "non-string YAML values and anchors are read",
			config: `required = { "example.com/replicas" = "3", "example.com/project" = "MyProject" }`,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    common: &common
      example.com/project: MyProject
      example.com/replicas: 3
    metadata:
      {{field}}: *common
  YAML
}`,
		},
		{
			name:   "null field is empty",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    metadata:
      {{field}}:
  YAML
}`,
			want: []issue{
				violation(`missing required {{kind}} "example.com/project" = "MyProject"`, 3, 15, 7).spanning(6),
			},
		},
		{
			name:   "field that isn't a mapping is one Violation",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    metadata:
      {{field}}: [a, b]
  YAML
}`,
			want: []issue{
				violation(`"metadata.{{field}}" must be a map, got sequence`, 3, 15, 7).spanning(6),
			},
		},
		{
			name:   "non-scalar key is one Violation",
			config: projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    metadata:
      {{field}}:
        ? [a, b]
        : x
        example.com/project: MyProject
  YAML
}`,
			want: []issue{
				violation(`"metadata.{{field}}" has a key that isn't a scalar, at YAML line 3`, 3, 15, 7).spanning(9),
			},
		},
	}, func(k kind) *core.Rule { return k.newRule() })
}

func TestManifestDocuments(t *testing.T) {
	twoEntries := `required = { "example.com/project" = "MyProject", "example.com/owner" = "*" }`
	runCases(t, []testCase{
		{
			name:   "two non-empty documents are one Violation",
			config: twoEntries,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    metadata:
      {{field}}:
        example.com/project: MyProject
    ---
    kind: Secret
  YAML
}`,
			want: []issue{
				violation(`yaml_body has 2 non-empty YAML documents: a kubectl_manifest must contain exactly one`, 3, 15, 7).spanning(9),
			},
		},
		{
			name:   "leading and trailing --- are ignored",
			config: twoEntries,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    ---
    # just a comment
    ---
    metadata:
      {{field}}:
        example.com/project: MyProject
        example.com/owner: me
    ---
  YAML
}`,
		},
		{
			name:   "invalid YAML is Unresolved, with the parse error",
			config: twoEntries,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = "metadata: [unclosed"
}`,
			want: []issue{
				unresolved(`unresolved required {{kind}} "example.com/project" = "MyProject": yaml_body is not valid YAML: yaml: line 1: did not find expected ',' or ']'`, 3, 15, 36),
				unresolved(`unresolved required {{kind}} "example.com/owner" (any value): yaml_body is not valid YAML: yaml: line 1: did not find expected ',' or ']'`, 3, 15, 36),
			},
		},
		{
			name:   "invalid YAML honours unresolved = error",
			config: "unresolved = \"error\"\n  " + projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = "metadata: [unclosed"
}`,
			want: []issue{
				violation(`unresolved required {{kind}} "example.com/project" = "MyProject": yaml_body is not valid YAML: yaml: line 1: did not find expected ',' or ']'`, 3, 15, 36),
			},
		},
		{
			name:   "invalid YAML honours unresolved = ignore",
			config: "unresolved = \"ignore\"\n  " + projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = "metadata: [unclosed"
}`,
		},
		{
			name:   "severity applies to the multi-document Violation",
			config: "severity = \"warning\"\n  " + projectConfig,
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = "a: 1\n---\nb: 2\n"
}`,
			want: []issue{
				unresolved(`yaml_body has 2 non-empty YAML documents: a kubectl_manifest must contain exactly one`, 3, 15, 34),
			},
		},
	}, func(k kind) *core.Rule { return k.newRule() })
}

func TestManifestModuleDir(t *testing.T) {
	// A real temp dir, so base_dir is absolute on every OS (Windows has no "/repo").
	base := filepath.ToSlash(t.TempDir())
	module := filepath.Join(base, "apps", "web")
	runCases(t, []testCase{
		{
			name:   "correct",
			config: "base_dir = \"" + base + "\"\n  required = { \"example.com/dir\" = \"{{ module_dir }}\" }",
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = <<-YAML
    metadata:
      {{field}}:
        example.com/dir: apps/web
  YAML
}`,
		},
		{
			name:   "wrong",
			config: "base_dir = \"" + base + "\"\n  required = { \"example.com/dir\" = \"{{ module_dir }}\" }",
			main: `
resource "kubectl_manifest" "cm" {
  yaml_body = yamlencode({ metadata = { {{field}} = { "example.com/dir" = "apps" } } })
}`,
			want: []issue{
				violation(`{{kind}} "example.com/dir" is "apps", expected "apps/web"`, 3, 77, 83),
			},
		},
	}, func(k kind) *core.Rule {
		return k.newRule().WithModuleLocator(func(tflint.Runner, string) (string, error) { return module, nil })
	})
}
