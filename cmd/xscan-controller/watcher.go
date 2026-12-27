package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/go-logr/logr"
	"github.com/openchack/xscan/internal/discover"
	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
)

// RuleSet is the rule set every Reconciler evaluates against, read at
// reconcile time so a rules change takes effect without rebuilding the
// reconcilers.
type RuleSet struct {
	p atomic.Pointer[[]*engine.Rule]
}

func (s *RuleSet) Load() []*engine.Rule {
	if p := s.p.Load(); p != nil {
		return *p
	}
	return nil
}

func (s *RuleSet) Store(rules []*engine.Rule) { s.p.Store(&rules) }

// rescanBuffer is the size of each watch's rescan event channel. Sends
// happen on a background goroutine, so this only smooths bursts.
const rescanBuffer = 64

// Watcher keeps the set of watched kinds in step with the rule set. It
// replaces planning the watches once at startup: Apply can be called again
// whenever the rules change (a rules ConfigMap was added, edited or
// deleted), and it then
//
//   - starts a watch for every kind the new rules need that isn't watched yet;
//   - queues every object of the kinds already watched for a rescan, so
//     each result reflects the new rules without waiting for the object
//     to change.
//
// A kind no rule needs any more stays watched, because controller-runtime
// can't stop one controller of a running manager. Its objects are rescanned
// too, against rules that no longer select them, which clears their
// results. Restarting the controller drops such watches.
type Watcher struct {
	Mapper     meta.RESTMapper
	GroupRegex *regexp.Regexp
	// CanWatch reports whether the controller may list and watch mapping's
	// resource in every namespace. A nil CanWatch allows everything.
	CanWatch func(ctx context.Context, mapping *meta.RESTMapping) (bool, error)
	// Watch starts a controller for gvk. The controller must also
	// reconcile every object sent on events.
	Watch func(gvk schema.GroupVersionKind, events <-chan event.GenericEvent) error
	// List returns every object of gvk, for a rescan.
	List  func(ctx context.Context, gvk schema.GroupVersionKind) ([]client.Object, error)
	Rules *RuleSet
	Log   logr.Logger

	mu            sync.Mutex
	watched       map[schema.GroupVersionKind]chan event.GenericEvent
	order         []schema.GroupVersionKind
	loggedMissing map[schema.GroupKind]bool
}

// Apply makes rules the active rule set, starts any watches it newly needs
// and rescans the kinds already watched. It returns a problem for each
// kind it needed but couldn't watch (no permission, or the watch failed to
// start), and the kinds the cluster doesn't serve. Neither stops the other
// kinds from being watched; Apply tries them again next time.
func (w *Watcher) Apply(ctx context.Context, rules []*engine.Rule) (problems []RuleProblem, missing []discover.Missing) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.watched == nil {
		w.watched = map[schema.GroupVersionKind]chan event.GenericEvent{}
		w.loggedMissing = map[schema.GroupKind]bool{}
	}

	// Swap the rules in before anything is queued, so every rescan below
	// already sees them.
	w.Rules.Store(rules)
	existing := append([]schema.GroupVersionKind(nil), w.order...)

	mappings, missing := discover.Targets(w.Mapper, rules, w.GroupRegex)
	for _, m := range missing {
		if !w.loggedMissing[m.GroupKind] {
			w.loggedMissing[m.GroupKind] = true
			w.Log.Info("skipping watch target: not available in this cluster", "group", m.GroupKind.Group, "kind", m.GroupKind.Kind, "reason", m.Err.Error())
		}
	}

	for _, mapping := range mappings {
		gvk := mapping.GroupVersionKind
		if _, ok := w.watched[gvk]; ok {
			continue
		}
		if w.CanWatch != nil {
			allowed, err := w.CanWatch(ctx, mapping)
			if err != nil {
				// Can't tell (the access review itself failed): try the
				// watch, as the controller did before it checked at all.
				w.Log.Info("could not check permission to watch; watching anyway", "gvk", gvk, "reason", err.Error())
			} else if !allowed {
				problems = append(problems, kindProblems(rules, gvk.GroupKind(), fmt.Sprintf(
					"no permission to list and watch %s; grant it with the Helm value rules.extraWatchPermissions", resourceName(mapping)))...)
				continue
			}
		}

		events := make(chan event.GenericEvent, rescanBuffer)
		if err := w.Watch(gvk, events); err != nil {
			problems = append(problems, kindProblems(rules, gvk.GroupKind(), fmt.Sprintf("starting a watch for %s: %v", gvk, err))...)
			continue
		}
		w.watched[gvk] = events
		w.order = append(w.order, gvk)
		w.Log.Info("watching", "gvk", gvk)
	}

	for _, gvk := range existing {
		w.rescan(ctx, gvk, w.watched[gvk])
	}
	return problems, missing
}

// Watched returns the kinds currently watched, in the order they started.
func (w *Watcher) Watched() []schema.GroupVersionKind {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]schema.GroupVersionKind(nil), w.order...)
}

// rescan queues every object of gvk on events, in the background so Apply
// never blocks on a controller that hasn't started consuming yet.
func (w *Watcher) rescan(ctx context.Context, gvk schema.GroupVersionKind, events chan<- event.GenericEvent) {
	go func() {
		objects, err := w.List(ctx, gvk)
		if err != nil {
			w.Log.Error(err, "listing objects to rescan", "gvk", gvk)
			return
		}
		for _, obj := range objects {
			select {
			case events <- event.GenericEvent{Object: obj}:
			case <-ctx.Done():
				return
			}
		}
	}()
}

// kindProblems is one RuleProblem per rule that selects gk.
func kindProblems(rules []*engine.Rule, gk schema.GroupKind, msg string) []RuleProblem {
	var problems []RuleProblem
	for _, rule := range rules {
		for _, sel := range rule.ResourceSelectors {
			if sel.ApiGroup == gk.Group && sel.Kind == gk.Kind {
				problems = append(problems, RuleProblem{RuleID: rule.ID, Error: msg})
				break
			}
		}
	}
	return problems
}

// resourceName is a mapping's resource as RBAC names it, e.g.
// "buckets.s3.aws.upbound.io" or "pods".
func resourceName(mapping *meta.RESTMapping) string {
	r := mapping.Resource
	if r.Resource == "" {
		r.Resource = strings.ToLower(mapping.GroupVersionKind.Kind) + "s"
	}
	if r.Group == "" {
		return r.Resource
	}
	return r.Resource + "." + r.Group
}
