package main

import (
	"context"
	"regexp"

	"github.com/openchack/xscan/internal/engine"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// PodGVK is a convenience GVK for tests (see reconciler_integration_test.go).
// Production watches every GVK any loaded rule targets, discovered
// dynamically from the rules (see watcher.go) — a Reconciler is just configured
// with one GVK at a time, Pod being the one tests exercise most.
var PodGVK = schema.GroupVersionKind{Group: "", Version: "v1", Kind: "Pod"}

// Reconciler evaluates every reconciled object of the configured GVK against
// the rule set and reports any violations via OnViolations. It fetches
// the object as unstructured rather than a typed Go struct so it composes
// directly with the engine's Resource type (map[string]interface{}) and
// works for any GVK, including CRDs, without a rewrite.
type Reconciler struct {
	client.Client
	GVK schema.GroupVersionKind
	// NamespaceRegex, if set, restricts reconciliation to namespaces whose
	// name matches. Nil means no filtering (every namespace is watched).
	NamespaceRegex *regexp.Regexp
	// NamespaceLabelSelector, if set, restricts reconciliation to namespaces
	// whose Namespace *object* has matching labels — distinct from
	// NamespaceRegex, which only looks at the name. Checking it costs an
	// extra Get per reconcile.
	NamespaceLabelSelector labels.Selector
	// Rules is a fixed rule set. RuleSet, if set, takes its place and is
	// read on every reconcile, so the rules can change while the
	// controller runs (see Watcher).
	Rules   []*engine.Rule
	RuleSet *RuleSet
	// CheckStatus also checks status.atProvider, the state the provider
	// observed (see engine.EvalOptions).
	CheckStatus bool
	// OnResult is called on every reconcile, even when there are zero
	// violations (object is clean, or was deleted). That's deliberate: a
	// Store keyed by NamespacedName relies on the unconditional call to
	// clear a stale entry once an object stops violating anything.
	OnResult func(name types.NamespacedName, violations []engine.Violation)
}

func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	// The namespace filters are about namespaces: a cluster-scoped object
	// (req.Namespace is "") is in none, so it is always scanned (#46).
	namespaced := req.Namespace != ""
	if namespaced && r.NamespaceRegex != nil && !r.NamespaceRegex.MatchString(req.Namespace) {
		return ctrl.Result{}, nil
	}

	if namespaced && r.NamespaceLabelSelector != nil {
		var ns corev1.Namespace
		if err := r.Get(ctx, types.NamespacedName{Name: req.Namespace}, &ns); err != nil {
			if apierrors.IsNotFound(err) {
				return ctrl.Result{}, nil
			}
			return ctrl.Result{}, err
		}
		if !r.NamespaceLabelSelector.Matches(labels.Set(ns.Labels)) {
			return ctrl.Result{}, nil
		}
	}

	var obj unstructured.Unstructured
	obj.SetGroupVersionKind(r.GVK)

	var violations []engine.Violation
	if err := r.Get(ctx, req.NamespacedName, &obj); err != nil {
		if !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
		// Object gone: report zero violations rather than returning early,
		// so OnResult still fires and any stored result for it gets cleared.
	} else {
		rules := r.Rules
		if r.RuleSet != nil {
			rules = r.RuleSet.Load()
		}
		for _, rule := range rules {
			violations = append(violations, engine.EvaluateWith(rule, obj.Object, engine.EvalOptions{CheckStatus: r.CheckStatus})...)
		}
	}

	if r.OnResult != nil {
		r.OnResult(req.NamespacedName, violations)
	}

	return ctrl.Result{}, nil
}
