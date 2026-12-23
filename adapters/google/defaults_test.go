package google_test

import (
	"testing"

	rt "github.com/UncleSamSwiss/tflint-ruleset-metadata/internal/ruletest"
)

// providers have defaults that differ between google, its alias and google-beta.
const providers = `
provider "google" {
  default_labels = { project = "myproject" }
}
provider "google" {
  alias          = "eu"
  default_labels = { project = "eu" }
}
provider "google-beta" {
  default_labels = { project = "beta" }
}
provider "google-beta" {
  alias          = "eu"
  default_labels = { project = "beta-eu" }
}`

func TestLabelsProviderDefaults(t *testing.T) {
	runCases(t, []testCase{
		{
			name:      "Required Entry supplied only by default_labels",
			config:    projectConfig,
			providers: providers,
			main: `
resource "google_storage_bucket" "b" {
}`,
		},
		{
			name:      "Required Entries supplied by both",
			config:    wildcardConfig,
			providers: providers,
			main: `
resource "google_storage_bucket" "b" {
  labels = { owner = "me" }
}`,
		},
		{
			name:      "a wrong value on the resource overrides a correct default",
			config:    projectConfig,
			providers: providers,
			main: `
resource "google_storage_bucket" "b" {
  labels = { project = "other" }
}`,
			want: []rt.Issue{
				violation(`label "project" is "other", expected "myproject"`, 3, 24, 31),
			},
		},
		{
			name:      "the resource's correct value overrides a wrong default",
			config:    projectConfig,
			providers: providers,
			main: `
resource "google_storage_bucket" "b" {
  provider = google-beta
  labels   = { project = "myproject" }
}`,
		},
		{
			name:      "a type that doesn't receive Provider Defaults is judged on its own labels",
			config:    projectConfig,
			providers: providers,
			main: `
resource "google_cloud_identity_group" "g" {
  labels = { other = "x" }
}`,
			want: []rt.Issue{
				violation(`missing required label "project" = "myproject"`, 3, 12, 27),
			},
		},
		{
			name:      "effective_labels and terraform_labels do not count as Provider Defaults",
			config:    wildcardConfig,
			providers: providers,
			main: `
resource "google_storage_bucket" "b" {
  effective_labels = { owner = "me" }
  terraform_labels = { owner = "me" }
}`,
			want: []rt.Issue{
				violation(`missing required label "owner" (any value)`, 2, 1, 37),
			},
		},
		{
			name:   "provider block without default_labels",
			config: projectConfig,
			providers: `
provider "google" {
  project = "p"
}`,
			main: `
resource "google_storage_bucket" "b" {
}`,
			want: []rt.Issue{
				violation(`missing labels: required label "project" = "myproject"`, 2, 1, 37),
			},
		},
	})
}

func TestLabelsProviderDefaultsSelection(t *testing.T) {
	runCases(t, []testCase{
		{
			name:      "provider = google-beta uses the unaliased google-beta block",
			config:    projectConfig,
			providers: providers,
			main: `
resource "google_storage_bucket" "b" {
  provider = google-beta
}`,
			want: []rt.Issue{
				violation(`label "project" is "beta", expected "myproject"`, 2, 1, 37),
			},
		},
		{
			name:      "provider = google-beta.eu uses the aliased google-beta block",
			config:    projectConfig,
			providers: providers,
			main: `
resource "google_storage_bucket" "b" {
  provider = google-beta.eu
}`,
			want: []rt.Issue{
				violation(`label "project" is "beta-eu", expected "myproject"`, 2, 1, 37),
			},
		},
		{
			name:      "provider = google.eu uses the aliased google block",
			config:    projectConfig,
			providers: providers,
			main: `
resource "google_storage_bucket" "b" {
  provider = google.eu
}`,
			want: []rt.Issue{
				violation(`label "project" is "eu", expected "myproject"`, 2, 1, 37),
			},
		},
		{
			name:   "without a provider argument google-beta is not used",
			config: projectConfig,
			providers: `
provider "google-beta" {
  default_labels = { project = "myproject" }
}`,
			main: `
resource "google_api_gateway_api" "a" {
}`,
			want: []rt.Issue{
				unresolved(`unresolved required label "project" = "myproject": the default_labels of provider "google" are not visible in this module (unseen_provider_defaults = "unresolved")`, 2, 1, 38),
			},
		},
	})
}

func TestLabelsProviderDefaultsUnknown(t *testing.T) {
	runCases(t, []testCase{{
		name:   "unknown default_labels make absent entries Unresolved",
		config: projectConfig,
		providers: `
variable "labels" {}
provider "google" {
  default_labels = var.labels
}`,
		main: `
resource "google_storage_bucket" "b" {
  labels = { other = "x" }
}`,
		want: []rt.Issue{
			unresolved(`unresolved required label "project" = "myproject": the default_labels of provider "google" are not fully known without a plan`, 3, 12, 27),
		},
	}})
}

const unseenResource = `
resource "google_storage_bucket" "b" {
  provider = google-beta
  labels   = { other = "x" }
}`

var (
	unseenUnresolved = unresolved(`unresolved required label "project" = "myproject": the default_labels of provider "google-beta" are not visible in this module (unseen_provider_defaults = "unresolved")`, 4, 14, 29)
	unseenViolation  = violation(`missing required label "project" = "myproject"`, 4, 14, 29)
)

func TestLabelsUnseenProviderDefaults(t *testing.T) {
	runCases(t, []testCase{
		{
			name:   "no provider block: absent entries are Unresolved by default",
			config: projectConfig,
			main:   unseenResource,
			want:   []rt.Issue{unseenUnresolved},
		},
		{
			name:   "only a google block: a google-beta resource doesn't see it",
			config: projectConfig,
			providers: `
provider "google" {
  default_labels = { project = "myproject" }
}`,
			main: unseenResource,
			want: []rt.Issue{unseenUnresolved},
		},
		{
			name:   `"none" in the plugin block`,
			plugin: `unseen_provider_defaults = "none"`,
			config: projectConfig,
			main:   unseenResource,
			want:   []rt.Issue{unseenViolation},
		},
		{
			name: `"none" in the rule`,
			config: `
rule "metadata_google_labels" {
  enabled                  = true
  required                 = { project = "myproject" }
  unseen_provider_defaults = "none"
}`,
			main: unseenResource,
			want: []rt.Issue{unseenViolation},
		},
		{
			name:   "no provider block, type that doesn't receive defaults: Violation",
			config: projectConfig,
			main: `
resource "google_cloud_identity_group" "g" {
  labels = { other = "x" }
}`,
			want: []rt.Issue{
				violation(`missing required label "project" = "myproject"`, 3, 12, 27),
			},
		},
	})
}
