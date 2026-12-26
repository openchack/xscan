package main

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/labels"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// RulesReconciler watches rules ConfigMaps and feeds each one's data into
// a RuleStore. When the store reports a change it calls OnChange, which in
// the running controller re-plans the watches and rescans (see
// Watcher.Apply).
type RulesReconciler struct {
	client.Client
	// Selector, if set, is re-checked against the ConfigMap's labels on
	// every reconcile. The manager's cache may hold ConfigMaps beyond this
	// selector (when exceptions share the namespace, see
	// configMapCacheOptions), and a ConfigMap whose label was removed must
	// stop contributing rules.
	Selector labels.Selector
	Store    *RuleStore
	OnChange func(ctx context.Context)
}

func (r *RulesReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var data map[string]string

	var cm corev1.ConfigMap
	if err := r.Get(ctx, req.NamespacedName, &cm); err != nil {
		if !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
		// Gone: fall through with no data, which removes its rules.
	} else if r.Selector == nil || r.Selector.Matches(labels.Set(cm.Labels)) {
		data = cm.Data
	}

	if r.Store.Set(req.NamespacedName, data) && r.OnChange != nil {
		ctrl.LoggerFrom(ctx).Info("rules ConfigMap changed", "configMap", req.NamespacedName, "keys", len(data))
		r.OnChange(ctx)
	}
	return ctrl.Result{}, nil
}
