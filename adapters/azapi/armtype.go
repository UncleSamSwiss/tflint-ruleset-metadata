package azapi

import (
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
