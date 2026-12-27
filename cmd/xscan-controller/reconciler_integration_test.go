//go:build integration

// Integration tests require a real cluster: `make kind-up` then
// `make test-integration` (or `go test -tags=integration ./...` once the
// kind cluster is up). Skipped by a plain `go test ./...`.
package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/engine"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestReconcileDetectsLatestTagPod(t *testing.T) {
	c := newTestClient(t)
	ns := createTestNamespace(t, c, "xscan-it-")

	createPod(t, c, ns, "nginx", "nginx:latest")

	captured := reconcile(t, c, PodGVK, nil, nil, ns, "nginx")

	if len(captured) != 1 {
		t.Fatalf("expected 1 violation, got %d: %+v", len(captured), captured)
	}
	if captured[0].RuleID != "kubernetes/Pod/no-latest-tag" {
		t.Fatalf("expected rule kubernetes/Pod/no-latest-tag, got %q", captured[0].RuleID)
	}
	if captured[0].Severity != "medium" {
		t.Fatalf("expected severity medium, got %q", captured[0].Severity)
	}
}

func TestReconcileCleanPodReportsNoViolations(t *testing.T) {
	c := newTestClient(t)
	ns := createTestNamespace(t, c, "xscan-it-")

	createPod(t, c, ns, "nginx", "nginx:1.27.0")

	captured := reconcile(t, c, PodGVK, nil, nil, ns, "nginx")

	if len(captured) != 0 {
		t.Fatalf("expected 0 violations for a pinned image, got %d: %+v", len(captured), captured)
	}
}

// TestReconcileIsGenericOverGVK proves the reconciler isn't hardcoded to
// Pod: pointed at ConfigMaps (a kind no rule targets), it must fetch the
// object correctly and report zero violations rather than erroring or
// silently misinterpreting the object as a Pod.
func TestReconcileIsGenericOverGVK(t *testing.T) {
	c := newTestClient(t)
	ns := createTestNamespace(t, c, "xscan-it-")

	configMapGVK := schema.GroupVersionKind{Group: "", Version: "v1", Kind: "ConfigMap"}
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "settings", Namespace: ns},
		Data:       map[string]string{"image": "nginx:latest"},
	}
	if err := c.Create(context.Background(), cm); err != nil {
		t.Fatalf("creating configmap: %v", err)
	}

	captured := reconcile(t, c, configMapGVK, nil, nil, ns, "settings")

	if len(captured) != 0 {
		t.Fatalf("expected 0 violations for a kind no rule targets, got %d: %+v", len(captured), captured)
	}
}

// TestReconcileFiltersByNamespaceRegex proves NamespaceRegex actually gates
// reconciliation: the same violating Pod is created in a namespace that
// matches the configured regex and one that doesn't, and only the matching
// one should produce a violation.
func TestReconcileFiltersByNamespaceRegex(t *testing.T) {
	c := newTestClient(t)
	allowedNS := createTestNamespace(t, c, "xscan-allow-")
	skippedNS := createTestNamespace(t, c, "xscan-skip-")

	createPod(t, c, allowedNS, "nginx", "nginx:latest")
	createPod(t, c, skippedNS, "nginx", "nginx:latest")

	nsRegex := regexp.MustCompile(`^xscan-allow-`)

	if got := reconcile(t, c, PodGVK, nsRegex, nil, allowedNS, "nginx"); len(got) != 1 {
		t.Fatalf("expected 1 violation for a namespace matching the regex, got %d: %+v", len(got), got)
	}
	if got := reconcile(t, c, PodGVK, nsRegex, nil, skippedNS, "nginx"); len(got) != 0 {
		t.Fatalf("expected 0 violations for a namespace not matching the regex, got %d: %+v", len(got), got)
	}
}

// TestReconcileFiltersByNamespaceLabelSelector proves NamespaceLabelSelector
// gates reconciliation on the *Namespace object's* labels (not the watched
// object's own labels, and not the namespace's name) — the other half of
// "Namespace selector: label selector + regex" from Todo.md.
func TestReconcileFiltersByNamespaceLabelSelector(t *testing.T) {
	c := newTestClient(t)
	allowedNS := createTestNamespaceWithLabels(t, c, "xscan-lbl-allow-", map[string]string{"xscan/scan": "true"})
	skippedNS := createTestNamespaceWithLabels(t, c, "xscan-lbl-skip-", map[string]string{"xscan/scan": "false"})

	createPod(t, c, allowedNS, "nginx", "nginx:latest")
	createPod(t, c, skippedNS, "nginx", "nginx:latest")

	sel, err := labels.Parse("xscan/scan=true")
	if err != nil {
		t.Fatalf("parsing label selector: %v", err)
	}

	if got := reconcile(t, c, PodGVK, nil, sel, allowedNS, "nginx"); len(got) != 1 {
		t.Fatalf("expected 1 violation for a namespace matching the label selector, got %d: %+v", len(got), got)
	}
	if got := reconcile(t, c, PodGVK, nil, sel, skippedNS, "nginx"); len(got) != 0 {
		t.Fatalf("expected 0 violations for a namespace not matching the label selector, got %d: %+v", len(got), got)
	}
}

// TestReconcileCallsOnResultEvenWhenObjectIsGone proves OnResult fires
// unconditionally, not just when there are violations. That's what lets a
// Store clear a stale entry when an object is deleted or becomes clean,
// instead of the last-seen violation lingering forever.
func TestReconcileCallsOnResultEvenWhenObjectIsGone(t *testing.T) {
	c := newTestClient(t)
	ns := createTestNamespace(t, c, "xscan-it-")

	rules, err := engine.LoadRules(xscan.DefaultRules())
	if err != nil {
		t.Fatalf("loading rules: %v", err)
	}

	called := false
	reconciler := &Reconciler{
		Client: c,
		GVK:    PodGVK,
		Rules:  rules,
		OnResult: func(_ types.NamespacedName, violations []engine.Violation) {
			called = true
			if len(violations) != 0 {
				t.Errorf("expected 0 violations for a nonexistent pod, got %+v", violations)
			}
		},
	}

	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: ns, Name: "does-not-exist"}}
	if _, err := reconciler.Reconcile(context.Background(), req); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if !called {
		t.Fatal("expected OnResult to be called even when the object doesn't exist")
	}
}

// reconcile loads the built-in rule set and calls Reconciler.Reconcile
// directly (rather than starting a manager and waiting on the async watch
// loop), which is the standard, fast, deterministic way to test a
// controller-runtime reconciler against a real API server. A nil nsRegex or
// nsLabelSelector means no filtering on that axis.
func reconcile(t *testing.T, c client.Client, gvk schema.GroupVersionKind, nsRegex *regexp.Regexp, nsLabelSelector labels.Selector, namespace, name string) []engine.Violation {
	t.Helper()

	rules, err := engine.LoadRules(xscan.DefaultRules())
	if err != nil {
		t.Fatalf("loading rules: %v", err)
	}

	var captured []engine.Violation
	reconciler := &Reconciler{
		Client:                 c,
		GVK:                    gvk,
		NamespaceRegex:         nsRegex,
		NamespaceLabelSelector: nsLabelSelector,
		Rules:                  rules,
		OnResult: func(_ types.NamespacedName, violations []engine.Violation) {
			captured = append(captured, violations...)
		},
	}

	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: namespace, Name: name}}
	if _, err := reconciler.Reconcile(context.Background(), req); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	return captured
}

// createPod sets seccompProfile explicitly so kubernetes/Pod/seccomp-profile-
// required doesn't also fire — these tests are each about one specific rule
// (no-latest-tag, namespace filtering, generic GVK handling), and an
// incidental second violation from an unrelated rule would silently change
// what "expected N violations" means as the rule set grows. Mirrors the same
// convention already used in cmd/xscan/main_test.go's test manifests.
func createPod(t *testing.T, c client.Client, namespace, name, image string) {
	t.Helper()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: corev1.PodSpec{
			SecurityContext: &corev1.PodSecurityContext{
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			},
			Containers: []corev1.Container{{Name: name, Image: image}},
		},
	}
	if err := c.Create(context.Background(), pod); err != nil {
		t.Fatalf("creating pod: %v", err)
	}
}

func createTestNamespace(t *testing.T, c client.Client, prefix string) string {
	t.Helper()
	return createTestNamespaceWithLabels(t, c, prefix, nil)
}

func createTestNamespaceWithLabels(t *testing.T, c client.Client, prefix string, labels map[string]string) string {
	t.Helper()
	ns := fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())

	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns, Labels: labels}}
	if err := c.Create(context.Background(), namespace); err != nil {
		t.Fatalf("creating namespace: %v", err)
	}
	t.Cleanup(func() {
		_ = c.Delete(context.Background(), namespace)
	})
	return ns
}

func newTestClient(t *testing.T) client.Client {
	t.Helper()
	c, err := client.New(loadKindConfig(t), client.Options{Scheme: scheme.Scheme})
	if err != nil {
		t.Fatalf("creating client: %v", err)
	}
	return c
}

// loadKindConfig loads the current kubeconfig context and refuses to run
// against anything that isn't a kind cluster, so a stray `go test
// -tags=integration` can't accidentally mutate a real cluster.
func loadKindConfig(t *testing.T) *rest.Config {
	t.Helper()

	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	raw, err := loadingRules.Load()
	if err != nil {
		t.Fatalf("loading kubeconfig: %v", err)
	}
	if !strings.HasPrefix(raw.CurrentContext, "kind-") {
		t.Fatalf("refusing to run integration tests against non-kind context %q (expected a \"kind-\" prefixed context; run `make kind-up`)", raw.CurrentContext)
	}

	cfg, err := clientcmd.NewDefaultClientConfig(*raw, &clientcmd.ConfigOverrides{}).ClientConfig()
	if err != nil {
		t.Fatalf("building rest config: %v", err)
	}
	return cfg
}
