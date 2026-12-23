package core_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/tflint"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/azurerm"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

const ruleName = "metadata_azurerm_tags"

// repo creates a temporary Repo Root (with a .git directory) containing the given
// subdirectories, and returns its absolute path.
func repo(t *testing.T, dirs ...string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, root, dirs...)
	return root
}

func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// at returns a rule whose linted module lives in dir.
func at(dir string) *core.Rule {
	return azurerm.NewTagsRule().WithModuleLocator(func(tflint.Runner, string) (string, error) {
		return dir, nil
	})
}

// check runs rule inside a rule set configured with pluginConfig (the body of the
// `plugin "metadata"` block) and ruleConfig (a .tflint.hcl with rule blocks).
func check(t *testing.T, rule *core.Rule, pluginConfig, ruleConfig, main string) ([]rt.Issue, error) {
	t.Helper()
	rs := core.NewRuleSet("test", rule)
	rt.ApplyPluginConfig(t, rs, pluginConfig)
	return rt.Run(t, rule, map[string]string{".tflint.hcl": ruleConfig, "main.tf": main})
}

func dirRule(extra string) string {
	return `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject", dir = "{{ module_dir }}" }
` + extra + `
}`
}

func issue(msg string, line, startCol, endCol int) rt.Issue {
	return rt.Issue{Rule: ruleName, Severity: tflint.ERROR, Message: msg, Range: rt.Range(line, startCol, endCol)}
}

func tags(dir string) string {
	return `
resource "azurerm_resource_group" "rg" {
  tags = { project = "MyProject", dir = "` + dir + `" }
}`
}

func TestModuleDir(t *testing.T) {
	root := repo(t, "infra/app/child")
	cases := []struct {
		name         string
		module       string
		pluginConfig string
		ruleExtra    string
		dirValue     string // replaces the default expected value "{{ module_dir }}"
		main         string
		want         []rt.Issue
	}{
		{
			name:   "correct value",
			module: "infra/app/child",
			main:   tags("infra/app/child"),
		},
		{
			name:   "wrong value",
			module: "infra/app/child",
			main:   tags("infra/app"),
			want:   []rt.Issue{issue(`tag "dir" is "infra/app", expected "infra/app/child"`, 3, 41, 52)},
		},
		{
			name:   "placeholder inside a longer value",
			module: "infra/app",
			main: `
resource "azurerm_resource_group" "rg" {
  tags = { project = "MyProject", dir = "repo:infra/app" }
}`,
			dirValue: "repo:{{module_dir}}",
		},
		{
			name:   "the Base Directory itself is .",
			module: "",
			main:   tags("."),
		},
		{
			name:         "plugin-level base_dir",
			module:       "infra/app",
			pluginConfig: `base_dir = "infra"`,
			main:         tags("app"),
		},
		{
			name:         "per-rule base_dir overrides the plugin block",
			module:       "infra/app/child",
			pluginConfig: `base_dir = "infra"`,
			ruleExtra:    `base_dir = "infra/app"`,
			main:         tags("child"),
		},
		{
			name:      "absolute base_dir",
			module:    "infra/app/child",
			ruleExtra: `base_dir = "` + filepath.ToSlash(filepath.Join(root, "infra")) + `"`,
			main:      tags("app/child"),
		},
		{
			name:      "base_dir with a trailing slash and dot segments",
			module:    "infra/app",
			ruleExtra: `base_dir = "./infra/"`,
			main:      tags("app"),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rule := dirRule(tc.ruleExtra)
			if tc.dirValue != "" {
				rule = strings.Replace(rule, "{{ module_dir }}", tc.dirValue, 1)
			}
			got, err := check(t, at(filepath.Join(root, filepath.FromSlash(tc.module))), tc.pluginConfig, rule, tc.main)
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			rt.AssertIssues(t, tc.want, got)
		})
	}
}

func TestModuleDirGitFile(t *testing.T) {
	// Worktrees and submodules have a .git file instead of a directory.
	outer := repo(t)
	root := filepath.Join(outer, "submodule")
	mkdirs(t, root, "app")
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: ../.git/modules/submodule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := check(t, at(filepath.Join(root, "app")), "", dirRule(""), tags("app"))
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	rt.AssertIssues(t, nil, got)
}

func TestModuleDirWithoutRepoRoot(t *testing.T) {
	root := t.TempDir() // no .git anywhere (unless the temp dir itself is inside a repo)
	mkdirs(t, root, "infra/app")
	module := filepath.Join(root, "infra", "app")
	if _, ok := core.FindRepoRoot(module); ok {
		t.Skip("the temp dir is inside a git repository")
	}

	t.Run("absolute base_dir works", func(t *testing.T) {
		got, err := check(t, at(module), `base_dir = "`+filepath.ToSlash(filepath.Join(root, "infra"))+`"`, dirRule(""), tags("app"))
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
		rt.AssertIssues(t, nil, got)
	})

	for name, pluginConfig := range map[string]string{"relative base_dir": `base_dir = "infra"`, "no base_dir": ``} {
		t.Run(name+" is a clear error", func(t *testing.T) {
			got, err := check(t, at(module), pluginConfig, dirRule(""), tags("app"))
			want := "metadata_azurerm_tags: {{ module_dir }}: no .git found in " + module + " or any parent directory; set an absolute base_dir"
			if err == nil || err.Error() != want {
				t.Fatalf("want error %q, got %v", want, err)
			}
			if len(got) != 0 {
				t.Fatalf("want no issues, got %v", got)
			}
		})
	}

	t.Run("not needed without {{ module_dir }}", func(t *testing.T) {
		got, err := check(t, at(module), `base_dir = "infra"`, `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject" }
}`, tags("app"))
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
		rt.AssertIssues(t, nil, got)
	})
}

func TestOutsideModule(t *testing.T) {
	root := repo(t, "infra/app", "other/app")
	outside := at(filepath.Join(root, "other", "app"))
	wrongDir := `
resource "azurerm_resource_group" "rg" {
  tags = { project = "MyProject", dir = "../other/app" }
}`
	noDir := `
resource "azurerm_resource_group" "rg" {
  tags = { project = "MyProject" }
}`
	wrongProject := `
resource "azurerm_resource_group" "rg" {
  tags = { project = "Other" }
}`
	outsideIssue := issue(`module is outside base_dir "`+filepath.ToSlash(filepath.Join(root, "infra"))+`": cannot resolve {{ module_dir }} for tag "dir"`, 2, 1, 39)

	cases := []struct {
		name         string
		pluginConfig string
		ruleExtra    string
		main         string
		want         []rt.Issue
	}{
		{
			name:         "skip (default): value not compared",
			pluginConfig: `base_dir = "infra"`,
			main:         wrongDir,
		},
		{
			name:         "skip: key still required",
			pluginConfig: `base_dir = "infra"`,
			main:         noDir,
			want:         []rt.Issue{issue(`missing required tag "dir" (any value)`, 3, 10, 35)},
		},
		{
			name:         "skip: other entries still checked",
			pluginConfig: "base_dir = \"infra\"\noutside_base_dir = \"skip\"",
			main:         `resource "azurerm_resource_group" "rg" { tags = { project = "Other", dir = "x" } }`,
			want:         []rt.Issue{issue(`tag "project" is "Other", expected "MyProject"`, 1, 61, 68)},
		},
		{
			name:         "error in the plugin block: one issue at the resource",
			pluginConfig: "base_dir = \"infra\"\noutside_base_dir = \"error\"",
			main:         wrongDir,
			want:         []rt.Issue{outsideIssue},
		},
		{
			name:         "error per rule overrides skip in the plugin block",
			pluginConfig: "base_dir = \"infra\"\noutside_base_dir = \"skip\"",
			ruleExtra:    `outside_base_dir = "error"`,
			main:         noDir,
			want:         []rt.Issue{outsideIssue},
		},
		{
			name:         "skip per rule overrides error in the plugin block",
			pluginConfig: "base_dir = \"infra\"\noutside_base_dir = \"error\"",
			ruleExtra:    `outside_base_dir = "skip"`,
			main:         wrongDir,
		},
		{
			name:         "error: other entries still checked",
			pluginConfig: "base_dir = \"infra\"\noutside_base_dir = \"error\"",
			main:         wrongProject,
			want: []rt.Issue{
				outsideIssue,
				issue(`tag "project" is "Other", expected "MyProject"`, 3, 22, 29),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := check(t, outside, tc.pluginConfig, dirRule(tc.ruleExtra), tc.main)
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			rt.AssertIssues(t, tc.want, got)
		})
	}

	t.Run("error uses the rule's severity", func(t *testing.T) {
		got, err := check(t, outside, "base_dir = \"infra\"\noutside_base_dir = \"error\"", dirRule(`severity = "warning"`), noDir)
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
		w := outsideIssue
		w.Severity = tflint.WARNING
		rt.AssertIssues(t, []rt.Issue{w}, got)
	})

	t.Run("error only for resources with a {{ module_dir }} entry", func(t *testing.T) {
		got, err := check(t, outside, "base_dir = \"infra\"\noutside_base_dir = \"error\"", `
rule "metadata_azurerm_tags" {
  enabled  = true
  required = { project = "MyProject" }
}`, noDir)
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
		rt.AssertIssues(t, nil, got)
	})
}

func TestOutsideBaseDirConfigErrors(t *testing.T) {
	root := repo(t, "app")
	rule := at(filepath.Join(root, "app"))

	t.Run("invalid value in the plugin block", func(t *testing.T) {
		rs := core.NewRuleSet("test", rule)
		err := rt.TryApplyPluginConfig(t, rs, `outside_base_dir = "ignore"`)
		want := `plugin "metadata": "outside_base_dir": must be "skip" or "error", got "ignore"`
		if err == nil || err.Error() != want {
			t.Fatalf("want error %q, got %v", want, err)
		}
	})

	t.Run("invalid value per rule", func(t *testing.T) {
		_, err := check(t, rule, "", dirRule(`outside_base_dir = "warn"`), tags("app"))
		want := `metadata_azurerm_tags: "outside_base_dir": must be "skip" or "error", got "warn"`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want error containing %q, got %v", want, err)
		}
	})
}

func TestRelativeModuleDir(t *testing.T) {
	sep := string(filepath.Separator)
	base := filepath.Join(sep+"repo", "infra")
	cases := []struct {
		module string
		want   string
		inside bool
	}{
		{filepath.Join(base, "app", "child"), "app/child", true},
		{base, ".", true},
		{base + sep, ".", true},
		{filepath.Join(sep+"repo", "other"), "", false},
		{filepath.Join(sep+"repo", "infra-old"), "", false},
		{sep + "repo", "", false},
	}
	for _, tc := range cases {
		got, inside := core.RelativeModuleDir(base, tc.module)
		if got != tc.want || inside != tc.inside {
			t.Errorf("RelativeModuleDir(%q, %q) = %q, %v; want %q, %v", base, tc.module, got, inside, tc.want, tc.inside)
		}
	}
}

func TestRelativeModuleDirWindows(t *testing.T) {
	if filepath.Separator != '\\' {
		t.Skip("Windows paths only")
	}
	got, inside := core.RelativeModuleDir(`C:\Repo\infra`, `C:\Repo\infra\app\child`)
	if got != "app/child" || !inside {
		t.Fatalf(`got %q, %v; want "app/child", true`, got, inside)
	}
	if _, inside := core.RelativeModuleDir(`C:\Repo\infra`, `D:\Repo\infra\app`); inside {
		t.Fatal("a module on another drive must be an Outside Module")
	}
}

func TestDefaultModuleLocator(t *testing.T) {
	// The module's directory is DefRange.Filename, which is relative to tflint's
	// start directory, joined with GetOriginalwd(). TestRunner's original wd is the
	// test's working directory: this package's directory, "core" in this repository.
	want := `tag "dir" is "x", expected "core"`
	got, err := check(t, azurerm.NewTagsRule(), "", dirRule(""), tags("x"))
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	rt.AssertIssues(t, []rt.Issue{issue(want, 3, 41, 44)}, got)
}
