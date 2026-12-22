// Package schemas holds the lists of Supported Types per rule, embedded in the binary.
//
// Each list is a text file with one resource type per line. Lines that are empty or
// start with '#' are ignored.
//
// TODO(#4): azurerm_tags.txt is hand-seeded; replace it with a generated list (go:generate).
package schemas

import (
	_ "embed"
	"strings"
)

//go:embed azurerm_tags.txt
var azurermTags string

// AzurermTags returns the azurerm resource types with a top-level `tags` attribute.
func AzurermTags() []string { return parse(azurermTags) }

func parse(list string) []string {
	var types []string
	for _, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		types = append(types, line)
	}
	return types
}
