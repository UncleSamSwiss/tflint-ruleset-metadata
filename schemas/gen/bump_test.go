package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testPins = `# Pinned provider versions.
hashicorp/azurerm 5.16.0
hashicorp/kubernetes 3.6.0
hashicorp/aws 6.0.0
Azure/azapi 2.14.0
hashicorp/google 8.0.0
hashicorp/google-beta 8.0.0
`

func TestBumpRaisesOutdatedPinsAndKeepsTheRest(t *testing.T) {
	latest := map[string]string{"hashicorp/azurerm": "5.17.0", "hashicorp/aws": "6.0.0", "hashicorp/kubernetes": "3.6.0", "Azure/azapi": "2.14.0", "hashicorp/google": "8.0.0", "hashicorp/google-beta": "8.0.0"}

	got, changes, err := Bump([]byte(testPins), func(source string) (string, error) { return latest[source], nil })
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	want := `# Pinned provider versions.
hashicorp/azurerm 5.17.0
hashicorp/kubernetes 3.6.0
hashicorp/aws 6.0.0
Azure/azapi 2.14.0
hashicorp/google 8.0.0
hashicorp/google-beta 8.0.0
`
	if string(got) != want {
		t.Errorf("pins differ\nwant:\n%s\ngot:\n%s", want, got)
	}
	wantChanges := []Change{{Source: "hashicorp/azurerm", From: "5.16.0", To: "5.17.0"}}
	if !reflect.DeepEqual(changes, wantChanges) {
		t.Errorf("want changes %v, got %v", wantChanges, changes)
	}
}

func TestBumpNeverDowngrades(t *testing.T) {
	got, changes, err := Bump([]byte(testPins), func(string) (string, error) { return "1.0.0", nil })
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if string(got) != testPins || len(changes) != 0 {
		t.Errorf("want no change, got changes %v and pins:\n%s", changes, got)
	}
}

func TestBumpFailsWhenTheLatestVersionCannotBeFound(t *testing.T) {
	_, _, err := Bump([]byte(testPins), func(string) (string, error) { return "", fmt.Errorf("registry down") })
	if err == nil {
		t.Fatal("want an error")
	}
}

func TestLatestVersionPicksTheHighestStableVersionFromTheRegistry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/providers/hashicorp/kubernetes/versions" {
			http.NotFound(w, r)
			return
		}
		// The registry lists versions unordered, prereleases included.
		fmt.Fprint(w, `{"versions":[{"version":"2.38.0"},{"version":"3.10.0"},{"version":"4.0.0-beta1"},{"version":"3.9.1"}]}`)
	}))
	defer srv.Close()

	got, err := LatestVersion(srv.Client(), srv.URL, "hashicorp/kubernetes")
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if got != "3.10.0" {
		t.Errorf("want 3.10.0, got %s", got)
	}
}

func TestLatestVersionFailsOnARegistryError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()

	if _, err := LatestVersion(srv.Client(), srv.URL, "hashicorp/nope"); err == nil {
		t.Fatal("want an error")
	}
}

func TestReportListsVersionChangesAndAddedAndRemovedTypesPerList(t *testing.T) {
	changes := []Change{{Source: "hashicorp/azurerm", From: "5.16.0", To: "5.17.0"}}
	before := map[string][]byte{
		"azurerm_tags.txt": []byte("# Code generated ... 5.16.0\nazurerm_a\nazurerm_gone\nazurerm_kept\n"),
		"labels.txt":       []byte("# header 1\nkubernetes_a\n"),
	}
	after := map[string][]byte{
		"azurerm_tags.txt": []byte("# Code generated ... 5.17.0\nazurerm_a\nazurerm_kept\nazurerm_new\nazurerm_new2\n"),
		"labels.txt":       []byte("# header 2\nkubernetes_a\n"),
	}

	got := Report(changes, before, after)

	want := "Bumps the pinned providers and regenerates the Supported Type lists.\n" +
		"\n" +
		"| Provider | From | To |\n" +
		"| --- | --- | --- |\n" +
		"| hashicorp/azurerm | 5.16.0 | 5.17.0 |\n" +
		"\n" +
		"## Supported Types\n" +
		"\n" +
		"### azurerm_tags.txt\n" +
		"\n" +
		"Added (2):\n" +
		"\n" +
		"- `azurerm_new`\n" +
		"- `azurerm_new2`\n" +
		"\n" +
		"Removed (1):\n" +
		"\n" +
		"- `azurerm_gone`\n" +
		"\n" +
		"### labels.txt\n" +
		"\n" +
		"No change.\n" +
		"\n" +
		removedTypesNote
	if got != want {
		t.Errorf("report differs\nwant:\n%s\ngot:\n%s", want, got)
	}
}

func TestReportForANewListShowsAllItsTypesAsAdded(t *testing.T) {
	got := Report(nil, map[string][]byte{}, map[string][]byte{"new.txt": []byte("a\n")})

	want := "Bumps the pinned providers and regenerates the Supported Type lists.\n" +
		"\n" +
		"| Provider | From | To |\n" +
		"| --- | --- | --- |\n" +
		"\n" +
		"## Supported Types\n" +
		"\n" +
		"### new.txt\n" +
		"\n" +
		"Added (1):\n" +
		"\n" +
		"- `a`\n" +
		"\n"
	if got != want {
		t.Errorf("report differs\nwant:\n%s\ngot:\n%s", want, got)
	}
}

// fakeRegistry serves the given latest version for each provider source.
func fakeRegistry(t *testing.T, latest map[string]string) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for source, v := range latest {
			if r.URL.Path == "/v1/providers/"+source+"/versions" {
				fmt.Fprintf(w, `{"versions":[{"version":"0.1.0"},{"version":%q}]}`, v)
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestBumpCommandUpdatesPinsRegeneratesListsAndWritesTheReport(t *testing.T) {
	dir := t.TempDir()
	pins := filepath.Join(dir, "versions.txt")
	report := filepath.Join(dir, "report.md")
	writeFile(t, pins, testPins)
	// The committed list before the bump: azurerm_role_assignment has since lost `tags`
	// and azurerm_kubernetes_cluster gained it (see testdata/schema.json).
	writeFile(t, filepath.Join(dir, "azurerm_tags.txt"), "# old\nazurerm_resource_group\nazurerm_role_assignment\n")
	registry := fakeRegistry(t, map[string]string{"hashicorp/azurerm": "5.17.0", "hashicorp/aws": "6.0.0", "hashicorp/kubernetes": "3.6.0", "Azure/azapi": "2.14.0", "hashicorp/google": "8.0.0", "hashicorp/google-beta": "8.0.0"})

	err := run([]string{"-bump", "-registry", registry, "-pins", pins, "-report", report,
		"-schema", "testdata/schema.json", "-bicep", "testdata/bicep", "-out", dir})
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if got := readFile(t, pins); !strings.Contains(got, "hashicorp/azurerm 5.17.0\nhashicorp/kubernetes 3.6.0\n") {
		t.Errorf("pins not bumped:\n%s", got)
	}
	if got := readFile(t, filepath.Join(dir, "azurerm_tags.txt")); !strings.HasPrefix(got, "# Code generated by schemas/gen from hashicorp/azurerm 5.17.0;") {
		t.Errorf("azurerm_tags.txt not regenerated for 5.17.0:\n%s", got)
	}
	got := readFile(t, report)
	for _, want := range []string{
		"| hashicorp/azurerm | 5.16.0 | 5.17.0 |\n",
		"### azurerm_tags.txt\n\nAdded (1):\n\n- `azurerm_kubernetes_cluster`\n\nRemoved (1):\n\n- `azurerm_role_assignment`\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "hashicorp/kubernetes |") {
		t.Errorf("report lists the unchanged kubernetes pin:\n%s", got)
	}
}

func TestBumpCommandChangesNothingWhenEveryPinIsLatest(t *testing.T) {
	dir := t.TempDir()
	pins := filepath.Join(dir, "versions.txt")
	report := filepath.Join(dir, "report.md")
	writeFile(t, pins, testPins)
	registry := fakeRegistry(t, map[string]string{"hashicorp/azurerm": "5.16.0", "hashicorp/aws": "6.0.0", "hashicorp/kubernetes": "3.6.0", "Azure/azapi": "2.14.0", "hashicorp/google": "8.0.0", "hashicorp/google-beta": "8.0.0"})

	err := run([]string{"-bump", "-registry", registry, "-pins", pins, "-report", report,
		"-schema", "testdata/schema.json", "-bicep", "testdata/bicep", "-out", dir})
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if got := readFile(t, pins); got != testPins {
		t.Errorf("pins changed:\n%s", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("want only the pins file in %s, got %v", dir, entries)
	}
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestApplyPinsSetsEachProvidersVersion(t *testing.T) {
	got, err := ApplyPins([]byte(testPins), []Provider{{Source: "hashicorp/azurerm"}, {Source: "hashicorp/kubernetes"}})
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if got[0].Version != "5.16.0" || got[1].Version != "3.6.0" {
		t.Errorf("want 5.16.0 and 3.6.0, got %s and %s", got[0].Version, got[1].Version)
	}
}

func TestApplyPinsFailsForAnUnpinnedProvider(t *testing.T) {
	_, err := ApplyPins([]byte(testPins), []Provider{{Source: "hashicorp/random"}})
	if err == nil {
		t.Fatal("want an error for a provider without a pin")
	}
}
