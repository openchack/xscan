//go:build integration

package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

const teamLabelRule = `
title: %s must carry a team label
severity: low
resourceSelectors:
  - { apiGroup: "", version: v1, kind: %s }
check: { path: metadata.labels.team, operator: notExists }
`

// TestRulesConfigMapsEndToEnd runs the controller's rules wiring (the same
// newWatcher, rulePlanner and RulesReconciler main uses) in a real manager
// against the kind cluster, with the built-in rules off, and changes the
// rules ConfigMap while it runs. It proves:
//
//   - a ConfigMap rule flags an existing object;
//   - adding a rule for a kind nothing watched yet (Service) starts a watch
//     for it without a restart;
//   - removing a rule clears the findings it made, without the object
//     changing;
//   - an invalid key is reported while the valid rules keep running.
func TestRulesConfigMapsEndToEnd(t *testing.T) {
	c := newTestClient(t)
	ns := createTestNamespace(t, c, "xscan-rules-it-")
	label := "xscan.openchack.com/rules-it"
	selector := labels.SelectorFromSet(labels.Set{label: "true"})

	createPod(t, c, ns, "web", "nginx:1.27.0")

	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "acme-rules", Namespace: ns, Labels: map[string]string{label: "true"}},
		Data:       map[string]string{"acme.Pod.require-team-label.yaml": fmt.Sprintf(teamLabelRule, "Pods", "Pod")},
	}
	if err := c.Create(context.Background(), cm); err != nil {
		t.Fatalf("creating rules ConfigMap: %v", err)
	}

	store, status := startRulesController(t, ns, selector)

	waitFor(t, "the ConfigMap rule to flag the Pod", func() bool {
		return hasViolation(store, ns, "web", "acme/Pod/require-team-label")
	})

	// A rule for a new kind, plus an invalid key next to it.
	updateConfigMap(t, c, cm, func(cm *corev1.ConfigMap) {
		cm.Data["acme.Service.require-team-label.yaml"] = fmt.Sprintf(teamLabelRule, "Services", "Service")
		cm.Data["acme.Pod.typo.yaml"] = "title: typo\nservrity: low\n"
	})
	createService(t, c, ns, "api")

	waitFor(t, "the new Service rule to flag the Service", func() bool {
		return hasViolation(store, ns, "api", "acme/Service/require-team-label")
	})
	waitFor(t, "the invalid key to be reported", func() bool {
		_, problems := status.Get()
		for _, p := range problems {
			if p.Key == "acme.Pod.typo.yaml" && strings.Contains(p.Error, "schema") {
				return true
			}
		}
		return false
	})
	if !hasViolation(store, ns, "web", "acme/Pod/require-team-label") {
		t.Error("the Pod rule stopped running when an invalid key was added next to it")
	}

	// Removing the Pod rule clears its finding by rescanning the Pod.
	updateConfigMap(t, c, cm, func(cm *corev1.ConfigMap) {
		delete(cm.Data, "acme.Pod.require-team-label.yaml")
	})
	waitFor(t, "the removed rule's finding to clear", func() bool {
		return !hasViolation(store, ns, "web", "acme/Pod/require-team-label")
	})
}

// startRulesController starts a manager watching rules ConfigMaps in ns,
// with the built-in rules off and reconciles limited to ns, and returns the
// result store and rule status it fills in. The manager stops at the end of
// the test.
func startRulesController(t *testing.T, ns string, selector labels.Selector) (*Store, *RuleStatus) {
	t.Helper()

	skipNameValidation := true
	mgr, err := ctrl.NewManager(loadKindConfig(t), ctrl.Options{
		Scheme:  scheme.Scheme,
		Metrics: metricsserver.Options{BindAddress: "0"},
		Cache:   configMapCacheOptions(configMapSource{Namespace: ns, Selector: selector}),
		// Controller names are unique per process, and each test starts
		// its own manager.
		Controller: config.Controller{SkipNameValidation: &skipNameValidation},
	})
	if err != nil {
		t.Fatalf("creating manager: %v", err)
	}

	store := NewStore()
	watcher := newWatcher(mgr, nil, &Reconciler{
		NamespaceRegex: regexp.MustCompile("^" + regexp.QuoteMeta(ns) + "$"),
		OnResult:       store.Set,
	})
	ruleStore := NewRuleStore(nil)
	status := &RuleStatus{}
	planner := &rulePlanner{Store: ruleStore, Watcher: watcher, Status: status, Log: ctrl.Log.WithName("rules-it")}

	ctx, cancel := context.WithCancel(context.Background())
	planner.Refresh(ctx)

	rulesReconciler := &RulesReconciler{Client: mgr.GetClient(), Selector: selector, Store: ruleStore, OnChange: planner.Refresh}
	if err := ctrl.NewControllerManagedBy(mgr).Named("rules-configmap").For(&corev1.ConfigMap{}).
		WithEventFilter(labelsMatchPredicate(selector)).Complete(rulesReconciler); err != nil {
		t.Fatalf("setting up rules controller: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- mgr.Start(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("manager: %v", err)
		}
	})
	return store, status
}

func hasViolation(store *Store, namespace, name, ruleID string) bool {
	for _, r := range store.All() {
		if r.Namespace != namespace || r.Name != name {
			continue
		}
		for _, v := range r.Violations {
			if v.RuleID == ruleID {
				return true
			}
		}
	}
	return false
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func updateConfigMap(t *testing.T, c client.Client, cm *corev1.ConfigMap, change func(*corev1.ConfigMap)) {
	t.Helper()
	var current corev1.ConfigMap
	if err := c.Get(context.Background(), types.NamespacedName{Namespace: cm.Namespace, Name: cm.Name}, &current); err != nil {
		t.Fatalf("getting ConfigMap: %v", err)
	}
	change(&current)
	if err := c.Update(context.Background(), &current); err != nil {
		t.Fatalf("updating ConfigMap: %v", err)
	}
}

func createService(t *testing.T, c client.Client, namespace, name string) {
	t.Helper()
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: corev1.ServiceSpec{
			Ports: []corev1.ServicePort{{Port: 80, TargetPort: intstr.FromInt32(8080)}},
		},
	}
	if err := c.Create(context.Background(), svc); err != nil {
		t.Fatalf("creating service: %v", err)
	}
}
