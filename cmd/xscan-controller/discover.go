package main

import (
	"regexp"

	"github.com/go-logr/logr"
	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/discover"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// discoverWatchGVKs returns the concrete GVKs to watch: the union of every
// rule's resourceSelector apiGroup+kind, optionally narrowed by
// apiGroupRegex, resolved to a concrete served version via the cluster's
// RESTMapper (see discover.Targets). A candidate whose CRD isn't installed
// in this cluster (e.g. an aws/s3 rule on a cluster without Crossplane's AWS
// provider) is skipped with a log line rather than failing startup — not
// every rule's target kind will exist in every cluster.
func discoverWatchGVKs(mapper meta.RESTMapper, rules []*xscan.Rule, apiGroupRegex *regexp.Regexp, log logr.Logger) []schema.GroupVersionKind {
	mappings, missing := discover.Targets(mapper, rules, apiGroupRegex)
	for _, m := range missing {
		log.Info("skipping watch target: not available in this cluster", "group", m.GroupKind.Group, "kind", m.GroupKind.Kind, "reason", m.Err.Error())
	}

	gvks := make([]schema.GroupVersionKind, 0, len(mappings))
	for _, mapping := range mappings {
		gvks = append(gvks, mapping.GroupVersionKind)
	}
	return gvks
}
