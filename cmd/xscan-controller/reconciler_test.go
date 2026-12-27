package main

import (
	"context"
	"testing"

	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/engine"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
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

	teamLabel, err := engine.ParseRule("acme/Pod/require-team-label", []byte(minimalRule))
	if err != nil {
		t.Fatal(err)
	}

	rules := &RuleSet{}
	var got []engine.Violation
	r := &Reconciler{
		Client:   c,
		GVK:      PodGVK,
		RuleSet:  rules,
		OnResult: func(_ types.NamespacedName, v []engine.Violation) { got = v },
	}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: "default", Name: "web"}}

	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("with no rules, got violations %+v", got)
	}

	rules.Store([]*engine.Rule{teamLabel})
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].RuleID != "acme/Pod/require-team-label" {
		t.Fatalf("after storing the rule, got %+v, want one acme/Pod/require-team-label violation", got)
	}
}

// TestReconcilerChecksStatusWhenAsked proves CheckStatus reaches the rule
// engine: a field the spec leaves out is reported from status.atProvider
// only when the Reconciler is told to look there.
func TestReconcilerChecksStatusWhenAsked(t *testing.T) {
	gvk := schema.GroupVersionKind{Group: "rds.aws.upbound.io", Version: "v1beta3", Kind: "Instance"}
	obj := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "rds.aws.upbound.io/v1beta3",
		"kind":       "Instance",
		"metadata":   map[string]interface{}{"name": "orders"},
		"spec":       map[string]interface{}{"forProvider": map[string]interface{}{"region": "eu-central-1"}},
		"status":     map[string]interface{}{"atProvider": map[string]interface{}{"storageEncrypted": false}},
	}}
	c := fake.NewClientBuilder().WithObjects(obj).Build()
	rules, err := engine.LoadRules(xscan.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}

	for _, checkStatus := range []bool{false, true} {
		var got []engine.Violation
		r := &Reconciler{
			Client:      c,
			GVK:         gvk,
			Rules:       rules,
			CheckStatus: checkStatus,
			OnResult:    func(_ types.NamespacedName, v []engine.Violation) { got = v },
		}
		if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Name: "orders"}}); err != nil {
			t.Fatal(err)
		}
		var encryption []engine.Violation
		for _, v := range got {
			if v.RuleID == "aws/rds/Instance/encryption-at-rest-required" {
				encryption = append(encryption, v)
			}
		}
		if want := map[bool]int{false: 0, true: 1}[checkStatus]; len(encryption) != want {
			t.Errorf("CheckStatus=%v: got %d encryption findings, want %d: %+v", checkStatus, len(encryption), want, got)
		}
	}
}
