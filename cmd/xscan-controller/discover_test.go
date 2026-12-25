package main

import (
	"regexp"
	"sort"
	"testing"

	xscan "github.com/openchack/xscan"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// fakeRESTMapper implements just enough of meta.RESTMapper for
// discoverWatchGVKs (only RESTMapping is called); every other method
// panics if exercised, since it shouldn't be for this function.
type fakeRESTMapper struct {
	meta.RESTMapper
	mappings map[schema.GroupKind]schema.GroupVersionKind
}

func (f *fakeRESTMapper) RESTMapping(gk schema.GroupKind, _ ...string) (*meta.RESTMapping, error) {
	gvk, ok := f.mappings[gk]
	if !ok {
		return nil, &meta.NoKindMatchError{GroupKind: gk}
	}
	return &meta.RESTMapping{GroupVersionKind: gvk}, nil
}

func rule(selectors ...xscan.ResourceSelector) *xscan.Rule {
	return &xscan.Rule{ResourceSelectors: selectors}
}

// TestDiscoverWatchGVKsSkipsMissingCRDs proves a rule targeting a kind whose
// CRD isn't installed in the cluster (e.g. aws/s3/Bucket on a cluster
// without Crossplane's AWS provider) is skipped rather than failing
// startup — not every rule's target kind will exist in every cluster.
func TestDiscoverWatchGVKsSkipsMissingCRDs(t *testing.T) {
	rules := []*xscan.Rule{
		rule(
			xscan.ResourceSelector{ApiGroup: "", Kind: "Pod"},
			xscan.ResourceSelector{ApiGroup: "kubernetes.crossplane.io", Kind: "Object"},
		),
		rule(xscan.ResourceSelector{ApiGroup: "s3.aws.upbound.io", Kind: "Bucket"}),
	}

	mapper := &fakeRESTMapper{mappings: map[schema.GroupKind]schema.GroupVersionKind{
		{Group: "", Kind: "Pod"}:                            {Group: "", Version: "v1", Kind: "Pod"},
		{Group: "kubernetes.crossplane.io", Kind: "Object"}: {Group: "kubernetes.crossplane.io", Version: "v1alpha2", Kind: "Object"},
		// Bucket deliberately absent: simulates its CRD not being installed.
	}}

	gvks := discoverWatchGVKs(mapper, rules, nil, log.Log)

	if len(gvks) != 2 {
		t.Fatalf("expected 2 discovered GVKs (Bucket's CRD isn't installed), got %d: %+v", len(gvks), gvks)
	}
	assertContainsKind(t, gvks, "Pod")
	assertContainsKind(t, gvks, "Object")
}

// TestDiscoverWatchGVKsDedupesAcrossRules proves two rules targeting the
// same GVK (e.g. two Pod rules) don't produce a duplicate watch/controller
// registration.
func TestDiscoverWatchGVKsDedupesAcrossRules(t *testing.T) {
	rules := []*xscan.Rule{
		rule(xscan.ResourceSelector{ApiGroup: "", Kind: "Pod"}),
		rule(xscan.ResourceSelector{ApiGroup: "", Kind: "Pod"}),
	}
	mapper := &fakeRESTMapper{mappings: map[schema.GroupKind]schema.GroupVersionKind{
		{Group: "", Kind: "Pod"}: {Group: "", Version: "v1", Kind: "Pod"},
	}}

	gvks := discoverWatchGVKs(mapper, rules, nil, log.Log)

	if len(gvks) != 1 {
		t.Fatalf("expected 1 deduped GVK, got %d: %+v", len(gvks), gvks)
	}
}

// TestDiscoverWatchGVKsFiltersByApiGroupRegex proves the apiGroup regex
// narrows the watch set even further than what the rules alone would need.
func TestDiscoverWatchGVKsFiltersByApiGroupRegex(t *testing.T) {
	rules := []*xscan.Rule{
		rule(xscan.ResourceSelector{ApiGroup: "", Kind: "Pod"}),
		rule(xscan.ResourceSelector{ApiGroup: "s3.aws.upbound.io", Kind: "Bucket"}),
	}
	mapper := &fakeRESTMapper{mappings: map[schema.GroupKind]schema.GroupVersionKind{
		{Group: "", Kind: "Pod"}:                     {Group: "", Version: "v1", Kind: "Pod"},
		{Group: "s3.aws.upbound.io", Kind: "Bucket"}: {Group: "s3.aws.upbound.io", Version: "v1beta1", Kind: "Bucket"},
	}}

	awsOnly := regexp.MustCompile(`\.aws\.`)
	gvks := discoverWatchGVKs(mapper, rules, awsOnly, log.Log)

	if len(gvks) != 1 || gvks[0].Kind != "Bucket" {
		t.Fatalf("expected only the aws Bucket GVK, got %+v", gvks)
	}
}

func assertContainsKind(t *testing.T, gvks []schema.GroupVersionKind, kind string) {
	t.Helper()
	for _, g := range gvks {
		if g.Kind == kind {
			return
		}
	}
	sorted := make([]string, len(gvks))
	for i, g := range gvks {
		sorted[i] = g.Kind
	}
	sort.Strings(sorted)
	t.Fatalf("expected a GVK with Kind %q, got kinds %v", kind, sorted)
}
