package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/openchack/xscan/internal/engine"
)

// kindRef is one --resource value: a kind such as ProviderConfig, and
// optionally its API group, as in ProviderConfig.aws.upbound.io.
type kindRef struct {
	kind    string
	group   string
	grouped bool
}

func (k kindRef) String() string {
	if k.grouped {
		return k.kind + "." + k.group
	}
	return k.kind
}

// matches reports whether kind in group is this kindRef: the kind is
// compared case-insensitively, the group (if given) exactly.
func (k kindRef) matches(kind, group string) bool {
	return strings.EqualFold(k.kind, kind) && (!k.grouped || k.group == group)
}

// resourceFilter is the --resource flag: the kinds to scan, or every kind
// if it's empty. It may be repeated and each value may be a comma-separated
// list.
type resourceFilter []kindRef

func (f *resourceFilter) String() string {
	parts := make([]string, 0, len(*f))
	for _, k := range *f {
		parts = append(parts, k.String())
	}
	return strings.Join(parts, ",")
}

func (f *resourceFilter) Set(value string) error {
	added := 0
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kind, group, grouped := strings.Cut(part, ".")
		if kind == "" {
			return fmt.Errorf("%q has no kind; want Kind or Kind.group, e.g. ProviderConfig or ProviderConfig.aws.upbound.io", part)
		}
		*f = append(*f, kindRef{kind: kind, group: group, grouped: grouped})
		added++
	}
	if added == 0 {
		return errors.New("want Kind or Kind.group, e.g. ProviderConfig or ProviderConfig.aws.upbound.io")
	}
	return nil
}

// matchesSelector reports whether sel checks a wanted kind. A wildcard
// selector checks every kind, so it always does.
func (f resourceFilter) matchesSelector(sel engine.ResourceSelector) bool {
	if sel.IsWildcard() {
		return true
	}
	for _, k := range f {
		if k.matches(sel.Kind, sel.ApiGroup) {
			return true
		}
	}
	return false
}

// matchesRule reports whether rule checks any of the wanted kinds. Every
// rule matches an empty filter.
func (f resourceFilter) matchesRule(rule *engine.Rule) bool {
	if len(f) == 0 {
		return true
	}
	for _, sel := range rule.ResourceSelectors {
		if f.matchesSelector(sel) {
			return true
		}
	}
	return false
}

// matchesResource reports whether resource is one of the wanted kinds, by
// its own apiVersion and kind. Every resource matches an empty filter.
func (f resourceFilter) matchesResource(resource engine.Resource) bool {
	if len(f) == 0 {
		return true
	}
	ref := engine.ResourceRefOf(resource)
	group, _, grouped := strings.Cut(ref.APIVersion, "/")
	if !grouped {
		group = "" // "v1": the core group
	}
	for _, k := range f {
		if k.matches(ref.Kind, group) {
			return true
		}
	}
	return false
}

// validate fails for a wanted kind no rule checks, so a typo like
// "Bukcet" is an error rather than a scan of nothing that passes.
func (f resourceFilter) validate(rules []*engine.Rule) error {
	for _, k := range f {
		if !(resourceFilter{k}).matchesAnyRule(rules) {
			return fmt.Errorf("--resource %q is not a kind any loaded rule checks; run xscan rules to see them", k.String())
		}
	}
	return nil
}

// matchesAnyRule reports whether a rule names a wanted kind. Wildcard
// selectors don't count, or every typo would pass.
func (f resourceFilter) matchesAnyRule(rules []*engine.Rule) bool {
	for _, r := range rules {
		for _, sel := range r.ResourceSelectors {
			if !sel.IsWildcard() && f.matchesSelector(sel) {
				return true
			}
		}
	}
	return false
}

// narrow returns rules cut down to the selectors for the wanted kinds, so
// cluster mode only lists those kinds. Rules with no such selector are
// dropped. With an empty filter it returns rules as they are.
func (f resourceFilter) narrow(rules []*engine.Rule) []*engine.Rule {
	if len(f) == 0 {
		return rules
	}
	var narrowed []*engine.Rule
	for _, r := range rules {
		var selectors []engine.ResourceSelector
		for _, sel := range r.ResourceSelectors {
			if f.matchesSelector(sel) {
				selectors = append(selectors, sel)
			}
		}
		if len(selectors) == 0 {
			continue
		}
		copied := *r
		copied.ResourceSelectors = selectors
		narrowed = append(narrowed, &copied)
	}
	return narrowed
}

// keeps reports whether r is of a wanted kind: every resource is, with no
// -resource flag.
func (f resourceFilter) keeps(r engine.Resource) bool {
	return len(f) == 0 || f.matchesResource(r)
}

const resourceFlagUsage = "scan only this `kind`, as Kind or Kind.group (e.g. ProviderConfig or ProviderConfig.aws.upbound.io); repeat it or separate kinds with commas"
