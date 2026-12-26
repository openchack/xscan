package main

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/cache"
)

// TestConfigMapCacheOptionsScopesToExactlyOneNamespace proves the
// ConfigMap watch is scoped to exactly -exceptions-namespace (the Helm
// chart's own release namespace), not cluster-wide — the apiserver-side
// watch itself excludes every other namespace, which is what lets exception
// ConfigMaps' RBAC be a namespaced Role rather than a cluster-wide
// ClusterRole permission on configmaps (see
// charts/xscan-controller/templates/role.yaml).
func TestConfigMapCacheOptionsScopesToExactlyOneNamespace(t *testing.T) {
	sel, err := labels.Parse("xscan.openchack.com/exceptions=true")
	if err != nil {
		t.Fatalf("parsing label selector: %v", err)
	}

	opts := configMapCacheOptions(configMapSource{Namespace: "xscan-system", Selector: sel})

	byObj := configMapByObject(t, opts)

	if len(byObj.Namespaces) != 1 {
		t.Fatalf("expected exactly 1 namespace configured, got %d: %+v", len(byObj.Namespaces), byObj.Namespaces)
	}

	cfg, ok := byObj.Namespaces["xscan-system"]
	if !ok {
		t.Fatalf("expected the configured namespace to be %q, got %+v", "xscan-system", byObj.Namespaces)
	}
	if cfg.LabelSelector == nil || cfg.LabelSelector.String() != sel.String() {
		t.Errorf("LabelSelector = %v, want %v", cfg.LabelSelector, sel)
	}

	// ByObject.Label (the cluster-wide-selector field) must stay unset:
	// using Namespaces is what makes this namespace-scoped rather than
	// "every namespace, filtered by label".
	if byObj.Label != nil {
		t.Errorf("expected ByObject.Label to be unset when scoping by namespace, got %v", byObj.Label)
	}
}

// configMapByObject finds the ConfigMap entry of opts.ByObject.
// map[client.Object]cache.ByObject can't be looked up with a freshly
// allocated &corev1.ConfigMap{} key (interface equality for a pointer type
// compares pointer identity, not pointee value), so find the entry by
// type-asserting the key instead.
func configMapByObject(t *testing.T, opts cache.Options) cache.ByObject {
	t.Helper()
	var byObj cache.ByObject
	found := 0
	for obj, cfg := range opts.ByObject {
		if _, ok := obj.(*corev1.ConfigMap); ok {
			byObj = cfg
			found++
		}
	}
	if found != 1 {
		t.Fatalf("expected exactly one *corev1.ConfigMap entry in ByObject, found %d: %+v", found, opts.ByObject)
	}
	return byObj
}

// TestConfigMapCacheOptionsSharedNamespaceWidensToTheNamespace covers
// exceptions and rules ConfigMaps living in the same namespace under
// different labels. The cache takes one label selector per namespace and
// selectors can't be OR'd, so the namespace is cached without one, and
// each reconciler re-checks its own selector (ExceptionsReconciler.Selector,
// RulesReconciler.Selector). It must still never widen beyond the
// namespace.
func TestConfigMapCacheOptionsSharedNamespaceWidensToTheNamespace(t *testing.T) {
	exc := labels.SelectorFromSet(labels.Set{"xscan.openchack.com/exceptions": "true"})
	rules := labels.SelectorFromSet(labels.Set{"xscan.openchack.com/rules": "true"})

	byObj := configMapByObject(t, configMapCacheOptions(
		configMapSource{Namespace: "xscan", Selector: exc},
		configMapSource{Namespace: "xscan", Selector: rules},
	))

	if len(byObj.Namespaces) != 1 {
		t.Fatalf("expected exactly 1 namespace, got %+v", byObj.Namespaces)
	}
	cfg, ok := byObj.Namespaces["xscan"]
	if !ok {
		t.Fatalf("expected namespace xscan, got %+v", byObj.Namespaces)
	}
	if cfg.LabelSelector != nil && !cfg.LabelSelector.Empty() {
		t.Errorf("LabelSelector = %v, want none (both selectors' ConfigMaps must be cached)", cfg.LabelSelector)
	}
}

func TestConfigMapCacheOptionsSeparateNamespacesKeepTheirSelectors(t *testing.T) {
	exc := labels.SelectorFromSet(labels.Set{"xscan.openchack.com/exceptions": "true"})
	rules := labels.SelectorFromSet(labels.Set{"xscan.openchack.com/rules": "true"})

	byObj := configMapByObject(t, configMapCacheOptions(
		configMapSource{Namespace: "team-a", Selector: exc},
		configMapSource{Namespace: "xscan", Selector: rules},
	))

	if len(byObj.Namespaces) != 2 {
		t.Fatalf("expected 2 namespaces, got %+v", byObj.Namespaces)
	}
	if got := byObj.Namespaces["team-a"].LabelSelector; got == nil || got.String() != exc.String() {
		t.Errorf("team-a selector = %v, want %v", got, exc)
	}
	if got := byObj.Namespaces["xscan"].LabelSelector; got == nil || got.String() != rules.String() {
		t.Errorf("xscan selector = %v, want %v", got, rules)
	}
}

func TestConfigMapCacheOptionsNoSourcesLeavesConfigMapsUncached(t *testing.T) {
	if opts := configMapCacheOptions(); len(opts.ByObject) != 0 {
		t.Errorf("expected no ByObject entries, got %+v", opts.ByObject)
	}
}
