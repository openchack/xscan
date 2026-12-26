package main

import (
	"context"
	"testing"

	xscan "github.com/openchack/xscan"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// TestReconcilerReadsTheCurrentRuleSet proves a Reconciler given a RuleSet
// evaluates whatever rules it holds at reconcile time, so swapping in a new
// rule set (a rules ConfigMap changed) takes effect on the next reconcile
// without rebuilding the controller.
func TestReconcilerReadsTheCurrentRuleSet(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "web", Image: "nginx:1.27.0"}}},
	}
	c := fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(pod).Build()

	teamLabel, err := xscan.ParseRule("acme/Pod/require-team-label", []byte(minimalRule))
	if err != nil {
		t.Fatal(err)
	}

	rules := &RuleSet{}
	var got []xscan.Violation
	r := &Reconciler{
		Client:   c,
		GVK:      PodGVK,
		RuleSet:  rules,
		OnResult: func(_ types.NamespacedName, v []xscan.Violation) { got = v },
	}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: "default", Name: "web"}}

	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("with no rules, got violations %+v", got)
	}

	rules.Store([]*xscan.Rule{teamLabel})
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].RuleID != "acme/Pod/require-team-label" {
		t.Fatalf("after storing the rule, got %+v, want one acme/Pod/require-team-label violation", got)
	}
}
