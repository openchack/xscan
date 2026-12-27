package main

import (
	"context"
	"regexp"
	"testing"

	"github.com/openchack/xscan/internal/engine"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const clusterRoleRule = `
title: t
severity: low
resourceSelectors:
  - { apiGroup: rbac.authorization.k8s.io, version: v1, kind: ClusterRole }
check: { path: metadata.labels.team, operator: notExists }
`

// Namespace filters narrow which namespaces are watched. A cluster-scoped
// object is in no namespace, so they don't apply to it (#46): before, the
// regex was matched against "" and the label selector looked up a
// Namespace named "", and either way the object was silently skipped.
func TestNamespaceFiltersApplyOnlyToNamespacedObjects(t *testing.T) {
	clusterRole := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "too-broad"}}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "billing"},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "web", Image: "nginx:1.27.0"}}},
	}
	billing := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "billing", Labels: map[string]string{"team": "billing"}}}
	c := fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(clusterRole, pod, billing).Build()

	crRule, err := engine.ParseRule("acme/ClusterRole/require-team-label", []byte(clusterRoleRule))
	if err != nil {
		t.Fatal(err)
	}
	podRule, err := engine.ParseRule("acme/Pod/require-team-label", []byte(minimalRule))
	if err != nil {
		t.Fatal(err)
	}
	clusterRoleGVK := schema.GroupVersionKind{Group: "rbac.authorization.k8s.io", Version: "v1", Kind: "ClusterRole"}
	shop := labels.SelectorFromSet(labels.Set{"team": "shop"})

	cases := []struct {
		name     string
		regex    *regexp.Regexp
		selector labels.Selector
		gvk      schema.GroupVersionKind
		rule     *engine.Rule
		req      types.NamespacedName
		want     int
	}{
		{"cluster-scoped, namespace regex set", regexp.MustCompile(`^shop$`), nil, clusterRoleGVK, crRule, types.NamespacedName{Name: "too-broad"}, 1},
		{"cluster-scoped, namespace label selector set", nil, shop, clusterRoleGVK, crRule, types.NamespacedName{Name: "too-broad"}, 1},
		{"namespaced, outside the regex", regexp.MustCompile(`^shop$`), nil, PodGVK, podRule, types.NamespacedName{Namespace: "billing", Name: "web"}, 0},
		{"namespaced, outside the label selector", nil, shop, PodGVK, podRule, types.NamespacedName{Namespace: "billing", Name: "web"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := -1
			r := &Reconciler{
				Client: c, GVK: tc.gvk, Rules: []*engine.Rule{tc.rule},
				NamespaceRegex: tc.regex, NamespaceLabelSelector: tc.selector,
				OnResult: func(_ types.NamespacedName, v []engine.Violation) { got = len(v) },
			}
			if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: tc.req}); err != nil {
				t.Fatal(err)
			}
			if max(got, 0) != tc.want {
				t.Fatalf("got %d violations (-1: not scanned at all), want %d", got, tc.want)
			}
		})
	}
}
