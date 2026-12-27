// Package discover resolves the kinds xscan's rules select to the concrete
// API resources a cluster serves. Both the controller (which watches them)
// and the CLI's cluster mode (which lists them once) use it, so the two
// always agree on what "every kind a rule applies to" means.
package discover

import (
	"regexp"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Missing is a kind some rule selects that the cluster couldn't map to a
// served resource, with the mapper's reason.
type Missing struct {
	GroupKind schema.GroupKind
	Err       error
}

// Targets returns a RESTMapping for every distinct apiGroup+kind in rules'
// resourceSelectors, optionally narrowed by apiGroupRegex, in first-seen
// order. The mapping carries the cluster's preferred served version, the
// resource plural and its scope (namespaced or cluster-wide).
//
// A kind the mapper can't resolve is returned in missing rather than
// failing: not every rule's target kind is installed in every cluster
// (e.g. an aws/s3 rule on a cluster without Crossplane's AWS provider).
// Callers decide which reasons are fatal; see meta.IsNoMatchError.
func Targets(mapper meta.RESTMapper, rules []*engine.Rule, apiGroupRegex *regexp.Regexp) (mappings []*meta.RESTMapping, missing []Missing) {
	seen := make(map[schema.GroupKind]bool)
	for _, rule := range rules {
		// A graph rule needs the resources scanned together, which only
		// xscan files --graph has; listing its kinds would find nothing.
		if rule.IsGraph() {
			continue
		}
		for _, sel := range rule.ResourceSelectors {
			// A wildcard selector checks what the other rules list; it
			// doesn't make the caller list every kind.
			if sel.IsWildcard() {
				continue
			}
			if apiGroupRegex != nil && !apiGroupRegex.MatchString(sel.ApiGroup) {
				continue
			}
			gk := schema.GroupKind{Group: sel.ApiGroup, Kind: sel.Kind}
			if seen[gk] {
				continue
			}
			seen[gk] = true

			mapping, err := mapper.RESTMapping(gk)
			if err != nil {
				missing = append(missing, Missing{GroupKind: gk, Err: err})
				continue
			}
			mappings = append(mappings, mapping)
		}
	}
	return mappings, missing
}
