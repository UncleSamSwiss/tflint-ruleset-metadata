package aws_test

import (
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/aws"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

// defaultsCase is a rule test with the provider blocks in their own file, as in most
// real modules.
type defaultsCase struct {
	name      string
	plugin    string // body of the plugin "metadata" block
	config    string
	providers string
	main      string
	want      []rt.Issue
}

func runDefaultsCases(t *testing.T, cases []defaultsCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rule := aws.NewTagsRule()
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

const awsProvider = `
provider "aws" {
  default_tags {
    tags = { project = "MyProject" }
  }
}`

func TestTagsProviderDefaults(t *testing.T) {
	runDefaultsCases(t, []defaultsCase{
		{
			name:      "Required Entry supplied only by default_tags",
			config:    projectConfig,
			providers: awsProvider,
			main: `
resource "aws_s3_bucket" "b" {
}`,
		},
		{
			name:      "Required Entry supplied only by default_tags, resource has other tags",
			config:    projectConfig,
			providers: awsProvider,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { other = "x" }
}`,
		},
		{
			name:      "Required Entries supplied by both",
			config:    wildcardConfig,
			providers: awsProvider,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { owner = "me" }
}`,
		},
		{
			name:      "the resource's correct value overrides a wrong default",
			config:    projectConfig,
			providers: wrongAwsProvider,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { project = "MyProject" }
}`,
		},
		{
			name:      "a wrong value on the resource overrides a correct default",
			config:    projectConfig,
			providers: awsProvider,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { project = "Other" }
}`,
			want: []rt.Issue{
				violation(`tag "project" is "Other", expected "MyProject"`, 3, 22, 29),
			},
		},
		{
			name:      "a wrong default is reported at the resource's tags",
			config:    projectConfig,
			providers: wrongAwsProvider,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { other = "x" }
}`,
			want: []rt.Issue{
				violation(`tag "project" is "Other", expected "MyProject"`, 3, 10, 25),
			},
		},
		{
			name:      "a wrong default is reported at a resource without tags",
			config:    projectConfig,
			providers: wrongAwsProvider,
			main: `
resource "aws_s3_bucket" "b" {
}`,
			want: []rt.Issue{
				violation(`tag "project" is "Other", expected "MyProject"`, 2, 1, 29),
			},
		},
		{
			name:      "an entry missing from both is reported at the resource without tags",
			config:    wildcardConfig,
			providers: awsProvider,
			main: `
resource "aws_s3_bucket" "b" {
}`,
			want: []rt.Issue{
				violation(`missing required tag "owner" (any value)`, 2, 1, 29),
			},
		},
		{
			name:      "a type that doesn't receive Provider Defaults is judged on its own tags",
			config:    projectConfig,
			providers: awsProvider,
			main: `
resource "aws_inspector_resource_group" "g" {
  tags = { other = "x" }
}`,
			want: []rt.Issue{
				violation(`missing required tag "project" = "MyProject"`, 3, 10, 25),
			},
		},
		{
			name:   "provider block without default_tags",
			config: projectConfig,
			providers: `
provider "aws" {
  region = "eu-west-1"
}`,
			main: `
resource "aws_s3_bucket" "b" {
}`,
			want: []rt.Issue{
				violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 29),
			},
		},
		{
			name:   "ignore_tags is not read",
			config: wildcardConfig,
			providers: `
provider "aws" {
  default_tags {
    tags = { project = "MyProject" }
  }
  ignore_tags {
    keys = ["owner", "project"]
  }
}`,
			main: `
resource "aws_s3_bucket" "b" {
}`,
			want: []rt.Issue{
				violation(`missing required tag "owner" (any value)`, 2, 1, 29),
			},
		},
	})
}

const wrongAwsProvider = `
provider "aws" {
  default_tags {
    tags = { project = "Other" }
  }
}`

// aliasedProviders has defaults that differ between the unaliased and the aliased block.
const aliasedProviders = `
provider "aws" {
  default_tags {
    tags = { project = "MyProject" }
  }
}
provider "aws" {
  alias = "west"
  default_tags {
    tags = { project = "West" }
  }
}`

func TestTagsProviderDefaultsAliases(t *testing.T) {
	runDefaultsCases(t, []defaultsCase{
		{
			name:      "no provider argument uses the unaliased block",
			config:    projectConfig,
			providers: aliasedProviders,
			main: `
resource "aws_s3_bucket" "b" {
}`,
		},
		{
			name:      "provider = aws uses the unaliased block",
			config:    projectConfig,
			providers: aliasedProviders,
			main: `
resource "aws_s3_bucket" "b" {
  provider = aws
}`,
		},
		{
			name:      "provider = aws.west uses the aliased block",
			config:    projectConfig,
			providers: aliasedProviders,
			main: `
resource "aws_s3_bucket" "b" {
  provider = aws.west
}`,
			want: []rt.Issue{
				violation(`tag "project" is "West", expected "MyProject"`, 2, 1, 29),
			},
		},
		{
			name:   "only an aliased block: a resource without provider argument doesn't see it",
			config: projectConfig,
			providers: `
provider "aws" {
  alias = "west"
  default_tags {
    tags = { project = "MyProject" }
  }
}`,
			main: `
resource "aws_s3_bucket" "b" {
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": the default_tags of provider "aws" are not visible in this module (unseen_provider_defaults = "unresolved")`, 2, 1, 29),
			},
		},
		{
			name:      "an alias that isn't in the module",
			config:    projectConfig,
			providers: aliasedProviders,
			main: `
resource "aws_s3_bucket" "b" {
  provider = aws.east
  tags     = { other = "x" }
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": the default_tags of provider "aws.east" are not visible in this module (unseen_provider_defaults = "unresolved")`, 4, 14, 29),
			},
		},
	})
}

func TestTagsProviderDefaultsUnknown(t *testing.T) {
	runDefaultsCases(t, []defaultsCase{
		{
			name:   "unknown default_tags make absent entries Unresolved",
			config: projectConfig,
			providers: `
variable "tags" {}
provider "aws" {
  default_tags {
    tags = var.tags
  }
}`,
			main: `
resource "aws_s3_bucket" "b" {
  tags = { other = "x" }
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": the default_tags of provider "aws" are not fully known without a plan`, 3, 10, 25),
			},
		},
		{
			name:   "partly unknown default_tags: known defaults are still checked",
			config: wildcardConfig,
			providers: `
variable "tags" {}
provider "aws" {
  default_tags {
    tags = merge(var.tags, { project = "Other" })
  }
}`,
			main: `
resource "aws_s3_bucket" "b" {
}`,
			want: []rt.Issue{
				violation(`tag "project" is "Other", expected "MyProject"`, 2, 1, 29),
				unresolved(`unresolved required tag "owner" (any value): the default_tags of provider "aws" are not fully known without a plan`, 2, 1, 29),
			},
		},
		{
			name:   "a default value that is unknown",
			config: projectConfig,
			providers: `
variable "project" {}
provider "aws" {
  default_tags {
    tags = { project = var.project }
  }
}`,
			main: `
resource "aws_s3_bucket" "b" {
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": its value is not known without a plan`, 2, 1, 29),
			},
		},
		{
			name:      "unknown resource tags keep their own reason",
			config:    wildcardConfig,
			providers: awsProvider,
			main: `
variable "unset" {}
resource "aws_s3_bucket" "b" {
  tags = var.unset
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "owner" (any value): tags are not fully known without a plan`, 4, 10, 19),
			},
		},
		{
			name:   "unknown resource tags and unknown default_tags: both reasons are given",
			config: projectConfig,
			providers: `
variable "tags" {}
provider "aws" {
  default_tags {
    tags = var.tags
  }
}`,
			main: `
variable "unset" {}
resource "aws_s3_bucket" "b" {
  tags = merge(var.unset, { other = "x" })
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": tags are not fully known without a plan; the default_tags of provider "aws" are not fully known without a plan`, 4, 10, 43),
			},
		},
	})
}

const unseenResource = `
resource "aws_s3_bucket" "b" {
  tags = { other = "x" }
}`

var (
	unseenUnresolved = unresolved(`unresolved required tag "project" = "MyProject": the default_tags of provider "aws" are not visible in this module (unseen_provider_defaults = "unresolved")`, 3, 10, 25)
	unseenViolation  = violation(`missing required tag "project" = "MyProject"`, 3, 10, 25)
)

func ruleWith(option string) string {
	return `
rule "metadata_aws_tags" {
  enabled  = true
  required = { project = "MyProject" }
  ` + option + `
}`
}

func TestTagsUnseenProviderDefaults(t *testing.T) {
	runDefaultsCases(t, []defaultsCase{
		{
			name:   "no provider block: absent entries are Unresolved by default",
			config: projectConfig,
			main:   unseenResource,
			want:   []rt.Issue{unseenUnresolved},
		},
		{
			name:   "no provider block, no tags: Unresolved, not missing tags",
			config: projectConfig,
			main: `
resource "aws_s3_bucket" "b" {
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": the default_tags of provider "aws" are not visible in this module (unseen_provider_defaults = "unresolved")`, 2, 1, 29),
			},
		},
		{
			name:   "no provider block: present entries are still checked",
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
			name:   "no provider block, type that doesn't receive defaults: Violation",
			config: projectConfig,
			main: `
resource "aws_inspector_resource_group" "g" {
  tags = { other = "x" }
}`,
			want: []rt.Issue{unseenViolation},
		},
		{
			name:   `"none" in the plugin block`,
			plugin: `unseen_provider_defaults = "none"`,
			config: projectConfig,
			main:   unseenResource,
			want:   []rt.Issue{unseenViolation},
		},
		{
			name:   `"none" in the rule`,
			config: ruleWith(`unseen_provider_defaults = "none"`),
			main:   unseenResource,
			want:   []rt.Issue{unseenViolation},
		},
		{
			name:   `"unresolved" in the rule overrides "none" in the plugin block`,
			plugin: `unseen_provider_defaults = "none"`,
			config: ruleWith(`unseen_provider_defaults = "unresolved"`),
			main:   unseenResource,
			want:   []rt.Issue{unseenUnresolved},
		},
		{
			name:   `"unresolved" in the plugin block`,
			plugin: `unseen_provider_defaults = "unresolved"`,
			config: projectConfig,
			main:   unseenResource,
			want:   []rt.Issue{unseenUnresolved},
		},
		{
			name:   "no provider block, partly unknown tags: both reasons are given",
			config: projectConfig,
			main: `
variable "unset" {}
resource "aws_s3_bucket" "b" {
  tags = merge(var.unset, { other = "x" })
}`,
			want: []rt.Issue{
				unresolved(`unresolved required tag "project" = "MyProject": tags are not fully known without a plan; the default_tags of provider "aws" are not visible in this module (unseen_provider_defaults = "unresolved")`, 4, 10, 43),
			},
		},
		{
			name:   `"none" without a provider block for a resource with no tags`,
			config: ruleWith(`unseen_provider_defaults = "none"`),
			main: `
resource "aws_s3_bucket" "b" {
}`,
			want: []rt.Issue{
				violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 29),
			},
		},
	})
}

func TestTagsUnseenProviderDefaultsConfigErrors(t *testing.T) {
	t.Run("invalid value in the plugin block", func(t *testing.T) {
		rs := core.NewRuleSet("test", aws.NewTagsRule())
		err := rt.TryApplyPluginConfig(t, rs, `unseen_provider_defaults = "ignore"`)
		want := `plugin "metadata": "unseen_provider_defaults": must be "unresolved" or "none", got "ignore"`
		if err == nil || err.Error() != want {
			t.Fatalf("want error %q, got %v", want, err)
		}
	})

	t.Run("invalid value per rule", func(t *testing.T) {
		got, err := rt.Run(t, aws.NewTagsRule(), map[string]string{
			".tflint.hcl": ruleWith(`unseen_provider_defaults = "Unresolved"`),
			"main.tf":     unseenResource,
		})
		want := `metadata_aws_tags: "unseen_provider_defaults": must be "unresolved" or "none", got "Unresolved"`
		if err == nil || err.Error() != want {
			t.Fatalf("want error %q, got %v", want, err)
		}
		if len(got) != 0 {
			t.Fatalf("want no issues on a config error, got %v", got)
		}
	})
}
