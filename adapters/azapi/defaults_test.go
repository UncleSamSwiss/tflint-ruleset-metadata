package azapi_test

import (
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/adapters/azapi"
	"github.com/UncleSamSwiss/tflint-ruleset-metadata/core"
	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

// defaultsCase is a rule test with the provider blocks in their own file, as in most
// real modules. An empty config means projectConfig.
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
			rule := azapi.NewTagsRule()
			rt.ApplyPluginConfig(t, core.NewRuleSet("test", rule), tc.plugin)
			config := tc.config
			if config == "" {
				config = projectConfig
			}
			files := map[string]string{".tflint.hcl": config, "main.tf": tc.main}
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

const azapiProvider = `
provider "azapi" {
  default_tags = { project = "MyProject" }
}`

const wrongAzapiProvider = `
provider "azapi" {
  default_tags = { project = "Other" }
}`

const resourceGroup = `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
}`

func TestTagsProviderDefaults(t *testing.T) {
	runDefaultsCases(t, []defaultsCase{
		{
			name:      "Required Entry supplied only by default_tags",
			providers: azapiProvider,
			main:      resourceGroup,
		},
		{
			name:      "a wrong default is reported at the resource",
			providers: wrongAzapiProvider,
			main:      resourceGroup,
			want:      []rt.Issue{violation(`tag "project" is "Other", expected "MyProject"`, 2, 1, 31)},
		},
		{
			name:      "an entry missing from default_tags is reported at the resource",
			config:    wildcardConfig,
			providers: azapiProvider,
			main:      resourceGroup,
			want:      []rt.Issue{violation(`missing required tag "owner" (any value)`, 2, 1, 31)},
		},
		{
			name:      "top-level tags replace default_tags as a whole",
			providers: azapiProvider,
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  tags = { other = "x" }
}`,
			want: []rt.Issue{violation(`missing required tag "project" = "MyProject"`, 4, 10, 25)},
		},
		{
			name:      "empty top-level tags replace default_tags",
			providers: azapiProvider,
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  tags = {}
}`,
			want: []rt.Issue{violation(`missing required tag "project" = "MyProject"`, 4, 10, 12)},
		},
		{
			name:      "body.tags replace default_tags as a whole",
			providers: azapiProvider,
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  body = {
    tags = { other = "x" }
  }
}`,
			want: []rt.Issue{violation(`missing required tag "project" = "MyProject"`, 5, 12, 27)},
		},
		{
			name:      "correct tags on the resource win over a wrong default",
			providers: wrongAzapiProvider,
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  body = { tags = { project = "MyProject" } }
}`,
		},
		{
			name:      "a body without tags receives default_tags",
			providers: wrongAzapiProvider,
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  body = { properties = {} }
}`,
			want: []rt.Issue{violation(`tag "project" is "Other", expected "MyProject"`, 2, 1, 31)},
		},
		{
			name:      "an ARM Type that can't carry tags receives no defaults",
			providers: wrongAzapiProvider,
			main: `
resource "azapi_resource" "subnet" {
  type = "Microsoft.Network/virtualNetworks/subnets@2024-05-01"
}`,
		},
		{
			name:      "an ARM Type excluded by exclude_arm_types receives no defaults",
			config:    ruleWith(`exclude_arm_types = ["Microsoft.Resources/resourceGroups"]`),
			providers: wrongAzapiProvider,
			main:      resourceGroup,
		},
		{
			name:   "an ARM Type excluded by exclude_arm_types isn't Unresolved for unseen defaults",
			config: ruleWith(`exclude_arm_types = ["Microsoft.Resources/resourceGroups"]`),
			main:   resourceGroup,
		},
		{
			name: "empty default_tags are no defaults",
			providers: `
provider "azapi" {
  default_tags = {}
}`,
			main: resourceGroup,
			want: []rt.Issue{violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 31)},
		},
		{
			name:      "a provider block without default_tags",
			providers: `provider "azapi" {}`,
			main:      resourceGroup,
			want:      []rt.Issue{violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 31)},
		},
	})
}

const wildcardConfig = `
rule "metadata_azapi_tags" {
  enabled  = true
  required = { project = "MyProject", owner = "*" }
}`

// aliasedProviders has defaults that differ between the unaliased and the aliased block.
const aliasedProviders = `
provider "azapi" {
  default_tags = { project = "MyProject" }
}
provider "azapi" {
  alias        = "west"
  default_tags = { project = "West" }
}`

func TestTagsProviderDefaultsAliases(t *testing.T) {
	runDefaultsCases(t, []defaultsCase{
		{
			name:      "no provider argument uses the unaliased block",
			providers: aliasedProviders,
			main:      resourceGroup,
		},
		{
			name:      "provider = azapi uses the unaliased block",
			providers: aliasedProviders,
			main: `
resource "azapi_resource" "rg" {
  type     = "Microsoft.Resources/resourceGroups@2024-03-01"
  provider = azapi
}`,
		},
		{
			name:      "provider = azapi.west uses the aliased block",
			providers: aliasedProviders,
			main: `
resource "azapi_resource" "rg" {
  type     = "Microsoft.Resources/resourceGroups@2024-03-01"
  provider = azapi.west
}`,
			want: []rt.Issue{violation(`tag "project" is "West", expected "MyProject"`, 2, 1, 31)},
		},
		{
			name: "only an aliased block: a resource without provider argument doesn't see it",
			providers: `
provider "azapi" {
  alias        = "west"
  default_tags = { project = "MyProject" }
}`,
			main: resourceGroup,
			want: []rt.Issue{unseenUnresolved},
		},
		{
			name:      "an alias that isn't in the module",
			providers: aliasedProviders,
			main: `
resource "azapi_resource" "rg" {
  type     = "Microsoft.Resources/resourceGroups@2024-03-01"
  provider = azapi.east
}`,
			want: []rt.Issue{unresolved(`unresolved required tag "project" = "MyProject": the default_tags of provider "azapi.east" are not visible in this module (unseen_provider_defaults = "unresolved")`, 2, 1, 31)},
		},
	})
}

func TestTagsProviderDefaultsUnknown(t *testing.T) {
	runDefaultsCases(t, []defaultsCase{
		{
			name: "unknown default_tags make the entries Unresolved",
			providers: `
variable "tags" {}
provider "azapi" {
  default_tags = var.tags
}`,
			main: resourceGroup,
			want: []rt.Issue{unresolved(`unresolved required tag "project" = "MyProject": the default_tags of provider "azapi" are not fully known without a plan`, 2, 1, 31)},
		},
		{
			name:   "partly unknown default_tags: known defaults are still checked",
			config: wildcardConfig,
			providers: `
variable "tags" {}
provider "azapi" {
  default_tags = merge(var.tags, { project = "Other" })
}`,
			main: resourceGroup,
			want: []rt.Issue{
				violation(`tag "project" is "Other", expected "MyProject"`, 2, 1, 31),
				unresolved(`unresolved required tag "owner" (any value): the default_tags of provider "azapi" are not fully known without a plan`, 2, 1, 31),
			},
		},
		{
			name: "unknown default_tags don't matter to a resource with tags",
			providers: `
variable "tags" {}
provider "azapi" {
  default_tags = var.tags
}`,
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  tags = { other = "x" }
}`,
			want: []rt.Issue{violation(`missing required tag "project" = "MyProject"`, 4, 10, 25)},
		},
		{
			name:      "an unknown body keeps its own reason",
			providers: wrongAzapiProvider,
			main: `
variable "body" {}

resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  body = var.body
}`,
			want: []rt.Issue{unresolved(`unresolved required tag "project" = "MyProject": tags are not fully known without a plan`, 6, 10, 18)},
		},
		{
			name:      "an unresolvable type without tags keeps its own reason",
			providers: wrongAzapiProvider,
			main: `
variable "type" {}

resource "azapi_resource" "x" {
  type = var.type
}`,
			want: []rt.Issue{unresolved(`unresolved required tag "project" = "MyProject": "type" is not known without a plan, so whether its ARM Type can carry tags is unknown`, 4, 1, 30)},
		},
	})
}

func ruleWith(option string) string {
	return `
rule "metadata_azapi_tags" {
  enabled  = true
  required = { project = "MyProject" }
  ` + option + `
}`
}

var (
	unseenUnresolved = unresolved(`unresolved required tag "project" = "MyProject": the default_tags of provider "azapi" are not visible in this module (unseen_provider_defaults = "unresolved")`, 2, 1, 31)
	unseenViolation  = violation(`missing tags: required tag "project" = "MyProject"`, 2, 1, 31)
)

func TestTagsUnseenProviderDefaults(t *testing.T) {
	runDefaultsCases(t, []defaultsCase{
		{
			name: "no provider block, no tags: Unresolved by default",
			main: resourceGroup,
			want: []rt.Issue{unseenUnresolved},
		},
		{
			name: "no provider block, tags set: unseen defaults don't matter",
			main: `
resource "azapi_resource" "rg" {
  type = "Microsoft.Resources/resourceGroups@2024-03-01"
  body = { tags = { other = "x" } }
}`,
			want: []rt.Issue{violation(`missing required tag "project" = "MyProject"`, 4, 19, 34)},
		},
		{
			name:   `"none" in the plugin block`,
			plugin: `unseen_provider_defaults = "none"`,
			main:   resourceGroup,
			want:   []rt.Issue{unseenViolation},
		},
		{
			name:   `"none" in the rule`,
			config: ruleWith(`unseen_provider_defaults = "none"`),
			main:   resourceGroup,
			want:   []rt.Issue{unseenViolation},
		},
		{
			name:   `"unresolved" in the rule overrides "none" in the plugin block`,
			plugin: `unseen_provider_defaults = "none"`,
			config: ruleWith(`unseen_provider_defaults = "unresolved"`),
			main:   resourceGroup,
			want:   []rt.Issue{unseenUnresolved},
		},
	})
}
