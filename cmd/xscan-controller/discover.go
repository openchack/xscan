package main

import (
	"regexp"

	"github.com/go-logr/logr"
	xscan "github.com/openchack/xscan"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// discoverWatchGVKs returns the concrete GVKs to watch: the union of every
// rule's resourceSelector apiGroup+kind, optionally narrowed by
// apiGroupRegex, resolved to a concrete served version via the cluster's
// RESTMapper. A candidate whose CRD isn't installed in this cluster (e.g. an
// aws/s3 rule on a cluster without Crossplane's AWS provider) is skipped
// with a log line rather than failing startup — not every rule's target
// kind will exist in every cluster.
func discoverWatchGVKs(mapper meta.RESTMapper, rules []*xscan.Rule, apiGroupRegex *regexp.Regexp, log logr.Logger) []schema.GroupVersionKind {
	type groupKind struct {
		group string
		kind  string
	}

	seen := make(map[groupKind]bool)
	var candidates []groupKind
	for _, rule := range rules {
		for _, sel := range rule.ResourceSelectors {
			if apiGroupRegex != nil && !apiGroupRegex.MatchString(sel.ApiGroup) {
				continue
			}
			gk := groupKind{group: sel.ApiGroup, kind: sel.Kind}
			if seen[gk] {
				continue
			}
			seen[gk] = true
			candidates = append(candidates, gk)
		}
	}

	var gvks []schema.GroupVersionKind
	for _, c := range candidates {
		mapping, err := mapper.RESTMapping(schema.GroupKind{Group: c.group, Kind: c.kind})
		if err != nil {
			log.Info("skipping watch target: not available in this cluster", "group", c.group, "kind", c.kind, "reason", err.Error())
			continue
		}
		gvks = append(gvks, mapping.GroupVersionKind)
	}
	return gvks
}
