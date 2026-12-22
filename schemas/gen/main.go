// Command gen generates the lists of Supported Types in the schemas package from the
// provider schemas (`terraform providers schema -json`) of the pinned providers below.
//
// It runs via `go generate ./schemas` and needs `terraform` on PATH (or -terraform),
// plus network access to download the providers. With -schema it reads an existing
// `terraform providers schema -json` output instead of running Terraform.
//
// To add a provider, add it to providers. To bump a provider, change its Version and
// run `go generate ./schemas` again.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// providers are the pinned providers and the lists generated from each.
var providers = []Provider{
	{
		Source:  "hashicorp/azurerm",
		Version: "5.16.0",
		Lists: []List{{
			File:        "azurerm_tags.txt",
			Description: "Supported Types of metadata_azurerm_tags: azurerm resource types with a top-level `tags` attribute.",
			Select:      HasAttribute("tags"),
		}},
	},
	{
		Source:  "hashicorp/kubernetes",
		Version: "3.6.0",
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
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("schemas/gen: ")
	schemaFile := flag.String("schema", "", "read `terraform providers schema -json` output from this file instead of running terraform")
	terraform := flag.String("terraform", "terraform", "terraform (or tofu) binary")
	outDir := flag.String("out", ".", "directory to write the lists to")
	flag.Parse()

	var schema []byte
	var err error
	if *schemaFile != "" {
		schema, err = os.ReadFile(*schemaFile)
	} else {
		schema, err = providerSchema(*terraform, providers)
	}
	if err != nil {
		log.Fatal(err)
	}

	files, err := Generate(schema, providers)
	if err != nil {
		log.Fatal(err)
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(*outDir, name), files[name], 0o644); err != nil {
			log.Fatal(err)
		}
		log.Printf("wrote %s", name)
	}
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
