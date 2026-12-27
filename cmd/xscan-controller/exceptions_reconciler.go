package main

import (
	"context"

	"github.com/openchack/xscan/internal/engine"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ExceptionsReconciler watches ConfigMaps (narrowed to a label selector via
// the manager's cache — see main.go) and turns each one's data into a set
// of Exceptions, mirroring Reconciler's (reconciler.go) shape but for
// ConfigMaps instead of the scanned resource kinds.
type ExceptionsReconciler struct {
	client.Client
	// Selector, if set, is re-checked against the ConfigMap's labels on
	// every reconcile: the manager's cache may hold ConfigMaps beyond this
	// selector when rules ConfigMaps share the namespace (see
	// configMapCacheOptions). A ConfigMap that doesn't match contributes
	// no exceptions.
	Selector labels.Selector
	// OnResult is called on every reconcile, even when there are zero
	// exceptions (ConfigMap has no parseable keys, or was deleted) — same
	// unconditional-call convention as Reconciler.OnResult, so an
	// ExceptionStore keyed by NamespacedName can clear a stale entry.
	OnResult func(name types.NamespacedName, exceptions []engine.Exception)
}

func (r *ExceptionsReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := ctrl.LoggerFrom(ctx)

	var cm corev1.ConfigMap
	var exceptions []engine.Exception
	if err := r.Get(ctx, req.NamespacedName, &cm); err != nil {
		if !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
		// ConfigMap gone: report zero exceptions rather than returning
		// early, so OnResult still fires and clears any stored entry.
	} else if r.Selector == nil || r.Selector.Matches(labels.Set(cm.Labels)) {
		for key, value := range cm.Data {
			parsed, err := engine.ParseExceptions(value)
			if err != nil {
				// A ConfigMap matching the selector might hold unrelated
				// data in some keys alongside its exceptions — skip just
				// this key rather than failing the whole reconcile.
				log.Info("skipping unparseable exceptions ConfigMap key", "configMap", req.NamespacedName, "key", key, "reason", err.Error())
				continue
			}
			exceptions = append(exceptions, parsed...)
		}
	}

	if r.OnResult != nil {
		r.OnResult(req.NamespacedName, exceptions)
	}

	return ctrl.Result{}, nil
}
