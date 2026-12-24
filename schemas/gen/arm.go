package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/schemas"
)

// The ARM Type lists of metadata_azapi_tags are generated from the bicep-types data
// that azapi embeds (internal/azure/generated in its repository): index.json maps each
// ARM Type to a ResourceType in one of the types.json files.
const (
	// armTypesFile lists the ARM Types that can carry tags.
	armTypesFile = "azapi_arm_types.txt"
	// armNewestFile lists the newest api-version of each type in armTypesFile.
	armNewestFile = "azapi_arm_newest.txt"
)

// bicepPrefix is where the bicep-types data lives in the azapi repository.
const bicepPrefix = "internal/azure/generated/"

// Bicep is azapi's bicep-types data. It calls visit for each of its files, with the
// file's slash-separated path relative to the data's root (e.g. "index.json").
type Bicep func(visit func(path string, r io.Reader) error) error

// BicepDir reads the bicep-types data from a directory.
func BicepDir(dir string) Bicep {
	return func(visit func(string, io.Reader) error) error {
		return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			return visit(filepath.ToSlash(rel), f)
		})
	}
}

// BicepTarball reads the bicep-types data from a source tarball of the azapi
// repository (.tar.gz, as GitHub serves it for a tag), streaming: nothing is written
// to disk. The tarball's top-level directory is ignored.
func BicepTarball(r io.Reader) Bicep {
	return func(visit func(string, io.Reader) error) error {
		gz, err := gzip.NewReader(r)
		if err != nil {
			return err
		}
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			if h.Typeflag != tar.TypeReg {
				continue
			}
			_, rest, ok := strings.Cut(h.Name, "/")
			if !ok || !strings.HasPrefix(rest, bicepPrefix) {
				continue
			}
			if err := visit(strings.TrimPrefix(rest, bicepPrefix), tr); err != nil {
				return err
			}
		}
	}
}

// bicepType is the part of a bicep-types type that ARM Type selection needs.
type bicepType struct {
	Type string `json:"$type"`
	Body *struct {
		Ref string `json:"$ref"`
	} `json:"body"`
	WritableScopes int `json:"writableScopes"`
	// Properties of an ObjectType, BaseProperties of a DiscriminatedObjectType.
	Properties     map[string]struct{ Flags int } `json:"properties"`
	BaseProperties map[string]struct{ Flags int } `json:"baseProperties"`
}

// readOnlyFlag is the ReadOnly bit of a bicep-types property's flags.
const readOnlyFlag = 2

// canCarryTags reports whether the ResourceType rt of a types.json file can carry
// tags: it has writable scopes, and its body is an object with a non-ReadOnly
// top-level `tags` property. A discriminated object counts through its base
// properties, which every variant has.
func canCarryTags(types []bicepType, rt bicepType) bool {
	if rt.WritableScopes == 0 || rt.Body == nil {
		return false
	}
	i, err := strconv.Atoi(strings.TrimPrefix(rt.Body.Ref, "#/"))
	if err != nil || i < 0 || i >= len(types) {
		return false
	}
	var props map[string]struct{ Flags int }
	switch body := types[i]; body.Type {
	case "ObjectType":
		props = body.Properties
	case "DiscriminatedObjectType":
		props = body.BaseProperties
	}
	tags, ok := props["tags"]
	return ok && tags.Flags&readOnlyFlag == 0
}

// GenerateARMTypes builds the ARM Type lists of metadata_azapi_tags from the
// bicep-types data of azapi (source and version name it in the file headers).
// ARM Types are lowercased: azapi compares them ignoring case.
func GenerateARMTypes(data Bicep, source, version string) (map[string][]byte, error) {
	var index map[string]struct {
		Ref string `json:"$ref"`
	}
	// taggable maps each ResourceType, as "<file>#/<n>", to whether it can carry tags.
	taggable := map[string]bool{}
	err := data(func(p string, r io.Reader) error {
		switch {
		case p == "index.json":
			var parsed struct {
				Resources map[string]struct {
					Ref string `json:"$ref"`
				} `json:"resources"`
			}
			if err := json.NewDecoder(r).Decode(&parsed); err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			index = parsed.Resources
		case path.Base(p) == "types.json":
			var types []bicepType
			if err := json.NewDecoder(r).Decode(&types); err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			for i, t := range types {
				if t.Type == "ResourceType" {
					taggable[p+"#/"+strconv.Itoa(i)] = canCarryTags(types, t)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading bicep-types data: %w", err)
	}
	if index == nil {
		return nil, errors.New("reading bicep-types data: no index.json")
	}

	var listed []string
	newest := map[string]string{} // type -> newest api-version
	tagged := map[string]bool{}   // types with an api-version that can carry tags
	for key, ref := range index {
		ok, found := taggable[ref.Ref]
		if !found {
			return nil, fmt.Errorf("bicep-types index.json: %s refers to %s, which is not a ResourceType", key, ref.Ref)
		}
		armType := strings.ToLower(key)
		typ, apiVersion, _ := strings.Cut(armType, "@")
		if n, seen := newest[typ]; !seen || schemas.CompareAPIVersions(apiVersion, n) > 0 {
			newest[typ] = apiVersion
		}
		if ok {
			listed = append(listed, armType)
			tagged[typ] = true
		}
	}
	if len(listed) == 0 {
		return nil, fmt.Errorf("%s: no ARM Type of %s %s can carry tags", armTypesFile, source, version)
	}
	var newestListed []string
	for typ := range tagged {
		newestListed = append(newestListed, typ+"@"+newest[typ])
	}

	return map[string][]byte{
		armTypesFile: listFile(source, version,
			"ARM Types (namespace/type@api-version, lowercase) of metadata_azapi_tags: those whose resource body has a writable top-level `tags` property.",
			listed),
		armNewestFile: listFile(source, version,
			"The newest api-version (with or without tags) of each ARM Type in "+armTypesFile+", lowercase.",
			newestListed),
	}, nil
}

// addARMTypes adds the ARM Type lists of the pinned azapi version to files. The
// bicep-types data is read from dir if set, otherwise streamed from the release
// tarball at url ({version} replaced by the pinned version).
func addARMTypes(files map[string][]byte, pinned []Provider, dir, url string) error {
	var version string
	for _, p := range pinned {
		if p.Source == azapiSource {
			version = p.Version
		}
	}
	if version == "" {
		return nil
	}
	generate := func(data Bicep) error {
		arm, err := GenerateARMTypes(data, azapiSource, version)
		for name, content := range arm {
			files[name] = content
		}
		return err
	}
	if dir != "" {
		return generate(BicepDir(dir))
	}

	url = strings.ReplaceAll(url, "{version}", version)
	log.Printf("downloading %s", url)
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	if err := generate(BicepTarball(resp.Body)); err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	return nil
}

// listFile renders a generated list: the header, then the sorted, deduplicated lines.
func listFile(source, version, description string, lines []string) []byte {
	sort.Strings(lines)
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "# Code generated by schemas/gen from %s %s; DO NOT EDIT.\n", source, version)
	fmt.Fprintf(&buf, "# %s\n", description)
	for i, l := range lines {
		if i > 0 && lines[i-1] == l {
			continue
		}
		fmt.Fprintln(&buf, l)
	}
	return buf.Bytes()
}
