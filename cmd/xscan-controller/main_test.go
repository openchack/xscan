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

	opts := configMapCacheOptions("xscan-system", sel)

	// map[client.Object]cache.ByObject can't be looked up with a freshly
	// allocated &corev1.ConfigMap{} key (interface equality for a pointer
	// type compares pointer identity, not pointee value) — find the entry
	// by type-asserting the key instead.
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
