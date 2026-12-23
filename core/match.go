package core

import (
	"fmt"

	"github.com/hashicorp/hcl/v2"
)

// Outcome is how one Required Entry fares against one resource.
type Outcome int

const (
	Pass Outcome = iota
	Violation
	// Unresolved: the entry can be neither confirmed nor rejected without a plan (ADR-0002).
	Unresolved
)

// Finding is the judgement of one Required Entry on one resource.
type Finding struct {
	Entry   Entry
	Outcome Outcome
	Message string
	Range   hcl.Range
}

// Match judges each Required Entry on its own against md (ADR-0002).
// resourceRange is where entries are reported when the metadata is missing entirely.
// Keys and values are compared case-sensitively (ADR-0003). Metadata that is
// Invalid gives a single Violation instead, which has no Entry. Metadata to Skip
// gives no findings.
func Match(kind Kind, required []Entry, md Metadata, resourceRange hcl.Range) []Finding {
	if md.Skip {
		return nil
	}
	if md.Invalid != "" {
		return []Finding{{Outcome: Violation, Message: md.Invalid, Range: md.Range}}
	}
	findings := make([]Finding, 0, len(required))
	for _, e := range required {
		findings = append(findings, matchEntry(kind, e, md, resourceRange))
	}
	return findings
}

func matchEntry(kind Kind, e Entry, md Metadata, resourceRange hcl.Range) Finding {
	if md.Missing {
		return Finding{e, Violation, fmt.Sprintf("missing %s: required %s", kind.Container, describe(kind, e)), resourceRange}
	}
	v, ok := md.Entries[e.Key]
	if !ok {
		if md.Incomplete {
			return Finding{e, Unresolved, fmt.Sprintf("unresolved required %s: %s", describe(kind, e), md.unresolvedReason(kind)), md.Range}
		}
		return Finding{e, Violation, fmt.Sprintf("missing required %s", describe(kind, e)), md.Range}
	}
	if e.IsWildcard() {
		return Finding{Entry: e, Outcome: Pass}
	}
	if v.Unknown {
		return Finding{e, Unresolved, fmt.Sprintf("unresolved required %s: its value is not known without a plan", describe(kind, e)), v.Range}
	}
	if v.Value == e.Expected {
		return Finding{Entry: e, Outcome: Pass}
	}
	return Finding{e, Violation, fmt.Sprintf("%s %q is %q, expected %q", kind.Singular, e.Key, v.Value, e.Expected), v.Range}
}

// unresolvedReason is why the absent entries of Incomplete md are Unresolved.
func (md Metadata) unresolvedReason(kind Kind) string {
	if md.UnresolvedReason != "" {
		return md.UnresolvedReason
	}
	return kind.Container + " are not fully known without a plan"
}

func describe(kind Kind, e Entry) string {
	if e.IsWildcard() {
		return fmt.Sprintf("%s %q (any value)", kind.Singular, e.Key)
	}
	return fmt.Sprintf("%s %q = %q", kind.Singular, e.Key, e.Expected)
}
