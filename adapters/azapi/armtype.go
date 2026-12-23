package azapi

import (
	"fmt"
	"strings"
	"sync"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/schemas"
)

// armData is the embedded ARM Type data, read on first use.
type armData struct {
	// listed holds the ARM Types that can carry tags.
	listed map[string]bool
	// newest maps each type in listed to the newest api-version azapi knows of it.
	newest map[string]string
}

var arm = sync.OnceValue(func() armData {
	d := armData{listed: map[string]bool{}, newest: map[string]string{}}
	for _, t := range schemas.Types(schemas.AzapiARMTypes) {
		d.listed[t] = true
	}
	for _, t := range schemas.Types(schemas.AzapiARMNewest) {
		typ, apiVersion, _ := strings.Cut(t, "@")
		d.newest[typ] = apiVersion
	}
	return d
})

// armTypeSet is a set of ARM Types, each "namespace/type" (every api-version) or
// "namespace/type@api-version", lowercase.
type armTypeSet map[string]bool

// newARMTypeSet returns the set of armTypes. Each must be in the embedded data:
// a known type, or a known api-version of one, ignoring case.
func newARMTypeSet(armTypes []string) (armTypeSet, error) {
	d := arm()
	set := armTypeSet{}
	for _, t := range armTypes {
		lower := strings.ToLower(t)
		typ, apiVersion, hasVersion := strings.Cut(lower, "@")
		newest, known := d.newest[typ]
		if !known || (hasVersion && !d.listed[lower] && apiVersion != newest) {
			return nil, fmt.Errorf("%q is not a known ARM Type of this rule", t)
		}
		set[lower] = true
	}
	return set, nil
}

// has reports whether the set contains armType ("namespace/type@api-version"),
// ignoring case.
func (s armTypeSet) has(armType string) bool {
	armType = strings.ToLower(armType)
	typ, _, _ := strings.Cut(armType, "@")
	return s[typ] || s[armType]
}

// canCarryTags reports whether the ARM Type armType ("namespace/type@api-version")
// can carry tags. Case is ignored, as azapi does. An api-version newer than every
// one azapi knows of the type (it's newer than the plugin's data) is judged by the
// newest known one. An unknown type, or an older api-version not in the list, can't.
func canCarryTags(armType string) bool {
	d := arm()
	armType = strings.ToLower(armType)
	if d.listed[armType] {
		return true
	}
	typ, apiVersion, ok := strings.Cut(armType, "@")
	newest, known := d.newest[typ]
	if !ok || !known || apiVersion <= newest {
		return false
	}
	return d.listed[typ+"@"+newest]
}
