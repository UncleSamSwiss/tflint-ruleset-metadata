package core_test

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

// readAt reads ReadMapAt(manifest, path...) from the resource "x" "y" in src and
// renders the result as one line per entry, plus the Incomplete flag and range.
func readAt(t *testing.T, src string, path ...string) string {
	t.Helper()
	runner, _ := rt.Runner(t, map[string]string{"main.tf": src})
	content, err := runner.GetResourceContent("x", &hclext.BodySchema{
		Attributes: []hclext.AttributeSchema{{Name: "manifest"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	md, err := core.ReadMapAt(runner, content.Blocks[0].Body.Attributes["manifest"].Expr, path...)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for k, v := range md.Entries {
		val := fmt.Sprintf("%q", v.Value)
		if v.Unknown {
			val = "unknown"
		}
		lines = append(lines, fmt.Sprintf("%s=%s @%s", k, val, pos(v.Range)))
	}
	sort.Strings(lines)
	lines = append(lines, fmt.Sprintf("incomplete=%t @%s", md.Incomplete, pos(md.Range)))
	return strings.Join(lines, "\n")
}

func pos(r hcl.Range) string {
	return fmt.Sprintf("%d,%d-%d,%d", r.Start.Line, r.Start.Column, r.End.Line, r.End.Column)
}

// Nested lookup, as kubernetes_manifest (manifest.metadata.annotations) and the
// argument of kubectl's yamlencode(...) need it.
func TestReadMapAtNested(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "fully known",
			src: `
resource "x" "y" {
  manifest = { metadata = { annotations = { a = "1" } } }
}`,
			want: `a="1" @3,49-3,52
incomplete=false @3,43-3,54`,
		},
		{
			name: "unknown sibling at each level",
			src: `
variable "u" {}
resource "x" "y" {
  manifest = { spec = var.u, metadata = { name = var.u, annotations = { a = "1", b = var.u } } }
}`,
			want: `a="1" @4,77-4,80
b=unknown @4,86-4,91
incomplete=false @4,71-4,93`,
		},
		{
			name: "merge() at each level, through a local",
			src: `
variable "u" {}
locals {
  meta = { annotations = { a = "1", b = var.u } }
}
resource "x" "y" {
  manifest = merge({ kind = var.u }, { metadata = merge(local.meta, { labels = {} }) })
}`,
			want: `a="1" @7,57-7,67
b=unknown @7,57-7,67
incomplete=false @7,57-7,67`,
		},
		{
			name: "unknown intermediate level",
			src: `
variable "u" {}
resource "x" "y" {
  manifest = { metadata = var.u }
}`,
			want: `incomplete=true @4,27-4,32`,
		},
		{
			name: "intermediate key absent, but an unknown merge argument could supply it",
			src: `
variable "u" {}
resource "x" "y" {
  manifest = merge({ kind = "A" }, var.u)
}`,
			want: `incomplete=true @4,14-4,42`,
		},
		{
			name: "outer level open, correct key present",
			src: `
variable "u" {}
resource "x" "y" {
  manifest = { metadata = merge({ annotations = { a = "1" } }, var.u) }
}`,
			want: `a="1" @4,55-4,58
incomplete=true @4,49-4,60`,
		},
		{
			name: "traversal of a local through an open level",
			src: `
variable "u" {}
locals {
  m = merge({ inner = { metadata = { annotations = { a = "1" } } } }, var.u)
}
resource "x" "y" {
  manifest = local.m.inner
}`,
			want: `a="1" @7,14-7,27
incomplete=true @7,14-7,27`,
		},
		{
			name: "intermediate key absent from fully known metadata",
			src: `
variable "u" {}
resource "x" "y" {
  manifest = { kind = var.u, metadata = { name = "n" } }
}`,
			want: `incomplete=false @4,41-4,55`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := readAt(t, tc.src, "metadata", "annotations")
			if got != tc.want {
				t.Fatalf("want:\n%s\ngot:\n%s", tc.want, got)
			}
		})
	}
}
