// Command gen generates the lists of Supported Types in the schemas package from the
// provider schemas (`terraform providers schema -json`) of the providers below, at the
// versions pinned in versions.txt.
//
// It runs via `go generate ./schemas` and needs `terraform` on PATH (or -terraform),
// plus network access to download the providers. With -schema it reads an existing
// `terraform providers schema -json` output instead of running Terraform.
//
// The ARM Type lists of metadata_azapi_tags come from azapi's bicep-types data
// instead (see arm.go), streamed from the source tarball of the pinned azapi release
// on GitHub; with -bicep it reads a local copy of that data.
//
// To bump the providers, run `go run ./gen -bump` in the schemas directory: it raises
// every pin in versions.txt to the latest stable version in the Terraform registry and
// regenerates the lists; -report writes a summary of the added and removed types. The
// scheduled workflow .github/workflows/bump-providers.yml does this and opens a PR.
//
// To add a provider, add it to providers and pin it in versions.txt. Each generated
// list NAME.txt is then embedded and read with schemas.Types("NAME").
package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// providers are the providers and the lists generated from each. Their versions come
// from the pins file (versions.txt).
var providers = []Provider{
	{
		Source: "hashicorp/azurerm",
		Lists: []List{{
			File:        "azurerm_tags.txt",
			Description: "Supported Types of metadata_azurerm_tags: azurerm resource types with a top-level `tags` attribute.",
			Select:      HasAttribute("tags"),
		}},
	},
	{
		Source: "hashicorp/aws",
		// Types with list-shaped tags (e.g. aws_autoscaling_group's `tag {}` blocks)
		// aren't Supported Types.
		Lists: []List{
			{
				File:        "aws_tags.txt",
				Description: "Supported Types of metadata_aws_tags: aws resource types with a top-level `tags` map attribute.",
				Select:      HasMapAttribute("tags"),
			},
			{
				// The provider merges default_tags into `tags_all` (ADR-0005).
				File:        "aws_tags_defaults.txt",
				Description: "Supported Types of metadata_aws_tags that receive Provider Defaults (default_tags): they also have `tags_all`.",
				Select:      All(HasMapAttribute("tags"), HasAttribute("tags_all")),
			},
		},
	},
	{
		Source: "hashicorp/google",
		// One rule covers google and google-beta, so both lists are unions.
		Lists: []List{
			{
				File:        "google_labels.txt",
				Description: "Supported Types of metadata_google_labels: google and google-beta resource types with a top-level `labels` map attribute.",
				Select:      HasMapAttribute("labels"),
				Also:        []string{"hashicorp/google-beta"},
			},
			{
				// The provider merges default_labels into `effective_labels` (ADR-0005).
				File:        "google_labels_defaults.txt",
				Description: "Supported Types of metadata_google_labels that receive Provider Defaults (default_labels): they also have `effective_labels`.",
				Select:      All(HasMapAttribute("labels"), HasAttribute("effective_labels")),
				Also:        []string{"hashicorp/google-beta"},
			},
		},
	},
	{
		// Its types are in the google lists.
		Source: "hashicorp/google-beta",
	},
	{
		Source: "hashicorp/kubernetes",
		// kubernetes_manifest's `manifest` is a dynamic attribute, so its metadata isn't
		// visible in the schema.
		Lists: []List{
			{
				File:        "kubernetes_annotations.txt",
				Description: "Supported Types of metadata_kubernetes_annotations: kubernetes resource types whose top-level `metadata` block has `annotations`, plus kubernetes_manifest.",
				Select:      HasBlockAttribute("metadata", "annotations"),
				Extra:       []string{"kubernetes_manifest"},
			},
			{
				File:        "kubernetes_labels.txt",
				Description: "Supported Types of metadata_kubernetes_labels: kubernetes resource types whose top-level `metadata` block has `labels`, plus kubernetes_manifest.",
				Select:      HasBlockAttribute("metadata", "labels"),
				Extra:       []string{"kubernetes_manifest"},
			},
		},
	},
	{
		// The ARM Type lists of azapi come from its bicep-types data (see arm.go).
		Source: azapiSource,
		Lists: []List{{
			File:        "azapi_tags.txt",
			Description: "Supported Types of metadata_azapi_tags: azapi resource types with a top-level `tags` attribute.",
			Select:      HasAttribute("tags"),
		}},
	},
}

// azapiSource is the provider whose bicep-types data the ARM Type lists come from.
const azapiSource = "Azure/azapi"

// defaultBicepURL is where the source tarball of an azapi release is downloaded from.
const defaultBicepURL = "https://codeload.github.com/Azure/terraform-provider-azapi/tar.gz/refs/tags/v{version}"

func main() {
	log.SetFlags(0)
	log.SetPrefix("schemas/gen: ")
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("gen", flag.ContinueOnError)
	schemaFile := fs.String("schema", "", "read `terraform providers schema -json` output from this file instead of running terraform")
	terraform := fs.String("terraform", "terraform", "terraform (or tofu) binary")
	outDir := fs.String("out", ".", "directory to write the lists to")
	pinsFile := fs.String("pins", "gen/versions.txt", "file with the pinned provider versions")
	bump := fs.Bool("bump", false, "first raise every pin to the latest stable version in the registry; does nothing if all pins are latest")
	registry := fs.String("registry", DefaultRegistry, "Terraform registry for -bump")
	reportFile := fs.String("report", "", "with -bump: write a Markdown summary of the version changes and added/removed types to this file")
	bicepDir := fs.String("bicep", "", "read azapi's bicep-types data (internal/azure/generated) from this directory instead of downloading it")
	bicepURL := fs.String("bicep-url", defaultBicepURL, "URL of the source tarball of the pinned azapi release; {version} is replaced by its version")
	if err := fs.Parse(args); err != nil {
		return err
	}

	pins, err := os.ReadFile(*pinsFile)
	if err != nil {
		return err
	}
	var changes []Change
	if *bump {
		client := &http.Client{Timeout: 30 * time.Second}
		pins, changes, err = Bump(pins, func(source string) (string, error) {
			return LatestVersion(client, *registry, source)
		})
		if err != nil {
			return err
		}
		if len(changes) == 0 {
			log.Print("all providers are at their latest version")
			return nil
		}
		for _, c := range changes {
			log.Printf("bumping %s from %s to %s", c.Source, c.From, c.To)
		}
	}
	pinned, err := ApplyPins(pins, providers)
	if err != nil {
		return err
	}

	var schema []byte
	if *schemaFile != "" {
		schema, err = os.ReadFile(*schemaFile)
	} else {
		schema, err = providerSchema(*terraform, pinned)
	}
	if err != nil {
		return err
	}
	files, err := Generate(schema, pinned)
	if err != nil {
		return err
	}
	if err := addARMTypes(files, pinned, *bicepDir, *bicepURL); err != nil {
		return err
	}

	before := map[string][]byte{}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
		if old, err := os.ReadFile(filepath.Join(*outDir, name)); err == nil {
			before[name] = old
		}
	}
	sort.Strings(names)
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(*outDir, name), files[name], 0o644); err != nil {
			return err
		}
		log.Printf("wrote %s", name)
	}
	if *bump {
		if err := os.WriteFile(*pinsFile, pins, 0o644); err != nil {
			return err
		}
		log.Printf("wrote %s", *pinsFile)
		if *reportFile != "" {
			if err := os.WriteFile(*reportFile, []byte(Report(changes, before, files)), 0o644); err != nil {
				return err
			}
			log.Printf("wrote %s", *reportFile)
		}
	}
	return nil
}

// providerSchema runs `terraform init` and `terraform providers schema -json` in a
// temporary configuration that requires exactly the pinned providers.
func providerSchema(terraform string, providers []Provider) ([]byte, error) {
	dir, err := os.MkdirTemp("", "tflint-ruleset-metadata-schemas-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	var cfg strings.Builder
	cfg.WriteString("terraform {\n  required_providers {\n")
	for _, p := range providers {
		name := p.Source[strings.LastIndex(p.Source, "/")+1:]
		fmt.Fprintf(&cfg, "    %s = {\n      source  = %q\n      version = %q\n    }\n", name, p.Source, p.Version)
	}
	cfg.WriteString("  }\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(cfg.String()), 0o644); err != nil {
		return nil, err
	}

	run := func(stdout *bytes.Buffer, args ...string) error {
		cmd := exec.Command(terraform, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "TF_IN_AUTOMATION=1", "CHECKPOINT_DISABLE=1")
		cmd.Stdout = stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s %s: %w", terraform, strings.Join(args, " "), err)
		}
		return nil
	}
	var initOut, schema bytes.Buffer
	if err := run(&initOut, "init", "-input=false", "-no-color"); err != nil {
		os.Stderr.Write(initOut.Bytes())
		return nil, err
	}
	if err := run(&schema, "providers", "schema", "-json"); err != nil {
		return nil, err
	}
	return schema.Bytes(), nil
}
