package main

import (
	"context"
	"regexp"
	"sort"
	"testing"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// fakeRESTMapper implements just enough of meta.RESTMapper for the
// Watcher (only RESTMapping is called); every other method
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

func rule(selectors ...engine.ResourceSelector) *engine.Rule {
	return &engine.Rule{ResourceSelectors: selectors}
}

// TestWatcherSkipsMissingCRDs proves a rule targeting a kind whose
// CRD isn't installed in the cluster (e.g. aws/s3/Bucket on a cluster
// without Crossplane's AWS provider) is skipped rather than failing
// startup — not every rule's target kind will exist in every cluster.
func TestWatcherSkipsMissingCRDs(t *testing.T) {
	rules := []*engine.Rule{
		rule(
			engine.ResourceSelector{ApiGroup: "", Kind: "Pod"},
			engine.ResourceSelector{ApiGroup: "kubernetes.crossplane.io", Kind: "Object"},
		),
		rule(engine.ResourceSelector{ApiGroup: "s3.aws.upbound.io", Kind: "Bucket"}),
	}

	mapper := &fakeRESTMapper{mappings: map[schema.GroupKind]schema.GroupVersionKind{
		{Group: "", Kind: "Pod"}:                            {Group: "", Version: "v1", Kind: "Pod"},
		{Group: "kubernetes.crossplane.io", Kind: "Object"}: {Group: "kubernetes.crossplane.io", Version: "v1alpha2", Kind: "Object"},
		// Bucket deliberately absent: simulates its CRD not being installed.
	}}

	gvks := watchedGVKs(mapper, rules, nil)

	if len(gvks) != 2 {
		t.Fatalf("expected 2 discovered GVKs (Bucket's CRD isn't installed), got %d: %+v", len(gvks), gvks)
	}
	assertContainsKind(t, gvks, "Pod")
	assertContainsKind(t, gvks, "Object")
}

// TestWatcherDedupesAcrossRules proves two rules targeting the
// same GVK (e.g. two Pod rules) don't produce a duplicate watch/controller
// registration.
func TestWatcherDedupesAcrossRules(t *testing.T) {
	rules := []*engine.Rule{
		rule(engine.ResourceSelector{ApiGroup: "", Kind: "Pod"}),
		rule(engine.ResourceSelector{ApiGroup: "", Kind: "Pod"}),
	}
	mapper := &fakeRESTMapper{mappings: map[schema.GroupKind]schema.GroupVersionKind{
		{Group: "", Kind: "Pod"}: {Group: "", Version: "v1", Kind: "Pod"},
	}}

	gvks := watchedGVKs(mapper, rules, nil)

	if len(gvks) != 1 {
		t.Fatalf("expected 1 deduped GVK, got %d: %+v", len(gvks), gvks)
	}
}

// TestWatcherFiltersByApiGroupRegex proves the apiGroup regex
// narrows the watch set even further than what the rules alone would need.
func TestWatcherFiltersByApiGroupRegex(t *testing.T) {
	rules := []*engine.Rule{
		rule(engine.ResourceSelector{ApiGroup: "", Kind: "Pod"}),
		rule(engine.ResourceSelector{ApiGroup: "s3.aws.upbound.io", Kind: "Bucket"}),
	}
	mapper := &fakeRESTMapper{mappings: map[schema.GroupKind]schema.GroupVersionKind{
		{Group: "", Kind: "Pod"}:                     {Group: "", Version: "v1", Kind: "Pod"},
		{Group: "s3.aws.upbound.io", Kind: "Bucket"}: {Group: "s3.aws.upbound.io", Version: "v1beta1", Kind: "Bucket"},
	}}

	awsOnly := regexp.MustCompile(`\.aws\.`)
	gvks := watchedGVKs(mapper, rules, awsOnly)

	if len(gvks) != 1 || gvks[0].Kind != "Bucket" {
		t.Fatalf("expected only the aws Bucket GVK, got %+v", gvks)
	}
}

// watchedGVKs runs one Watcher.Apply, starting no real controllers, and
// returns the kinds it decided to watch.
func watchedGVKs(mapper meta.RESTMapper, rules []*engine.Rule, apiGroupRegex *regexp.Regexp) []schema.GroupVersionKind {
	w := &Watcher{
		Mapper:     mapper,
		GroupRegex: apiGroupRegex,
		Watch:      func(schema.GroupVersionKind, <-chan event.GenericEvent) error { return nil },
		List:       func(context.Context, schema.GroupVersionKind) ([]client.Object, error) { return nil, nil },
		Rules:      &RuleSet{},
		Log:        log.Log,
	}
	w.Apply(context.Background(), rules)
	return w.Watched()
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
