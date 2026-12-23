package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	version "github.com/hashicorp/go-version"
)

// The pins file (versions.txt) holds one "<source> <version>" line per provider, e.g.
// "hashicorp/azurerm 5.16.0". Empty lines and lines starting with '#' are comments.

// Change is one provider whose pinned version Bump raised.
type Change struct {
	Source, From, To string
}

// pinLine splits a pins file line into source and version; ok is false for comments.
func pinLine(line string) (source, ver string, ok bool, err error) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", false, nil
	}
	fields := strings.Fields(trimmed)
	if len(fields) != 2 {
		return "", "", false, fmt.Errorf("pins: want \"<source> <version>\", got %q", line)
	}
	return fields[0], fields[1], true, nil
}

// ApplyPins returns providers with each Version set from the pins file. Every
// provider must be pinned.
func ApplyPins(pins []byte, providers []Provider) ([]Provider, error) {
	versions := map[string]string{}
	for _, line := range strings.Split(string(pins), "\n") {
		source, ver, ok, err := pinLine(line)
		if err != nil {
			return nil, err
		}
		if ok {
			versions[source] = ver
		}
	}
	out := make([]Provider, len(providers))
	for i, p := range providers {
		ver, ok := versions[p.Source]
		if !ok {
			return nil, fmt.Errorf("pins: provider %s is not pinned", p.Source)
		}
		p.Version = ver
		out[i] = p
	}
	return out, nil
}

// Bump raises every pin in the pins file to the version latest returns for its source,
// if that is newer. Comments and formatting are kept. It returns the new file and the
// pins that changed, in file order.
func Bump(pins []byte, latest func(source string) (string, error)) ([]byte, []Change, error) {
	lines := strings.Split(string(pins), "\n")
	var changes []Change
	for i, line := range lines {
		source, ver, ok, err := pinLine(line)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			continue
		}
		newest, err := latest(source)
		if err != nil {
			return nil, nil, fmt.Errorf("latest version of %s: %w", source, err)
		}
		current, err := version.NewVersion(ver)
		if err != nil {
			return nil, nil, fmt.Errorf("pins: %s: %w", source, err)
		}
		candidate, err := version.NewVersion(newest)
		if err != nil {
			return nil, nil, fmt.Errorf("latest version of %s: %w", source, err)
		}
		if !candidate.GreaterThan(current) {
			continue
		}
		lines[i] = source + " " + newest
		changes = append(changes, Change{Source: source, From: ver, To: newest})
	}
	return []byte(strings.Join(lines, "\n")), changes, nil
}

// DefaultRegistry is the Terraform registry LatestVersion queries by default.
const DefaultRegistry = "https://registry.terraform.io"

// LatestVersion returns the highest stable (non-prerelease) version of a provider,
// e.g. source "hashicorp/azurerm", from the registry's provider versions API.
func LatestVersion(client *http.Client, registry, source string) (string, error) {
	url := strings.TrimSuffix(registry, "/") + "/v1/providers/" + source + "/versions"
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	var body struct {
		Versions []struct {
			Version string `json:"version"`
		} `json:"versions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("GET %s: %w", url, err)
	}
	var newest *version.Version
	for _, v := range body.Versions {
		parsed, err := version.NewVersion(v.Version)
		if err != nil || parsed.Prerelease() != "" {
			continue
		}
		if newest == nil || parsed.GreaterThan(newest) {
			newest = parsed
		}
	}
	if newest == nil {
		return "", fmt.Errorf("GET %s: no stable version", url)
	}
	return newest.Original(), nil
}

// removedTypesNote ends a Report that removes a Supported Type.
const removedTypesNote = "> [!WARNING]\n" +
	"> A removed type that is still named in a test fixture fails CI on this PR. For users, an `exclude`\n" +
	"> that names a removed type becomes a configuration error, so mention it in the release notes.\n"

// Report renders the pull request body for a bump: the version changes and, per
// generated list (before = committed files, after = regenerated ones), the Supported
// Types that were added or removed.
func Report(changes []Change, before, after map[string][]byte) string {
	var b strings.Builder
	b.WriteString("Bumps the pinned providers and regenerates the Supported Type lists.\n\n")
	b.WriteString("| Provider | From | To |\n| --- | --- | --- |\n")
	for _, c := range changes {
		fmt.Fprintf(&b, "| %s | %s | %s |\n", c.Source, c.From, c.To)
	}
	b.WriteString("\n## Supported Types\n\n")

	files := make([]string, 0, len(after))
	for name := range after {
		// The ARM Type lists get their own section; the newest api-versions are
		// derived from the ARM Types.
		if name != armTypesFile && name != armNewestFile {
			files = append(files, name)
		}
	}
	sort.Strings(files)
	anyRemoved := reportLists(&b, files, before, after)
	if _, ok := after[armTypesFile]; ok {
		b.WriteString("## ARM Types\n\nARM Types (type@api-version) that can carry tags, for metadata_azapi_tags.\n\n")
		anyRemoved = reportLists(&b, []string{armTypesFile}, before, after) || anyRemoved
	}
	if anyRemoved {
		b.WriteString(removedTypesNote)
	}
	return b.String()
}

// reportLists writes the added and removed lines of each generated list in files, and
// reports whether any was removed.
func reportLists(b *strings.Builder, files []string, before, after map[string][]byte) bool {
	anyRemoved := false
	for _, name := range files {
		old, cur := listTypes(before[name]), listTypes(after[name])
		added, removed := difference(cur, old), difference(old, cur)
		fmt.Fprintf(b, "### %s\n\n", name)
		if len(added) == 0 && len(removed) == 0 {
			b.WriteString("No change.\n\n")
		}
		for _, section := range []struct {
			title string
			types []string
		}{{"Added", added}, {"Removed", removed}} {
			if len(section.types) == 0 {
				continue
			}
			fmt.Fprintf(b, "%s (%d):\n\n", section.title, len(section.types))
			for _, t := range section.types {
				fmt.Fprintf(b, "- `%s`\n", t)
			}
			b.WriteString("\n")
		}
		anyRemoved = anyRemoved || len(removed) > 0
	}
	return anyRemoved
}

// listTypes returns the resource types of a generated list, as a set.
func listTypes(list []byte) map[string]bool {
	types := map[string]bool{}
	for _, line := range strings.Split(string(list), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			types[line] = true
		}
	}
	return types
}

// difference returns the sorted members of a that are not in b.
func difference(a, b map[string]bool) []string {
	var out []string
	for t := range a {
		if !b[t] {
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}
