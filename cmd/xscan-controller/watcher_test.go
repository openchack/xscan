package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

var (
	podGK     = schema.GroupKind{Kind: "Pod"}
	serviceGK = schema.GroupKind{Kind: "Service"}
	bucketGK  = schema.GroupKind{Group: "s3.aws.upbound.io", Kind: "Bucket"}
	podGVK    = schema.GroupVersionKind{Version: "v1", Kind: "Pod"}
	svcGVK    = schema.GroupVersionKind{Version: "v1", Kind: "Service"}
)

func ruleFor(id string, gk schema.GroupKind) *engine.Rule {
	return &engine.Rule{ID: id, ResourceSelectors: []engine.ResourceSelector{{ApiGroup: gk.Group, Kind: gk.Kind}}}
}

// fakeWatchTarget records what the Watcher asks of the manager.
type fakeWatchTarget struct {
	mu       sync.Mutex
	started  []schema.GroupVersionKind
	channels map[schema.GroupVersionKind]<-chan event.GenericEvent
	objects  map[schema.GroupVersionKind][]client.Object
	denied   map[schema.GroupKind]bool
	failNext bool
}

func newFakeWatchTarget() *fakeWatchTarget {
	return &fakeWatchTarget{
		channels: map[schema.GroupVersionKind]<-chan event.GenericEvent{},
		objects:  map[schema.GroupVersionKind][]client.Object{},
		denied:   map[schema.GroupKind]bool{},
	}
}

func (f *fakeWatchTarget) watcher() *Watcher {
	return &Watcher{
		Mapper: &fakeRESTMapper{mappings: map[schema.GroupKind]schema.GroupVersionKind{
			podGK:     podGVK,
			serviceGK: svcGVK,
		}},
		CanWatch: func(_ context.Context, m *meta.RESTMapping) (bool, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return !f.denied[m.GroupVersionKind.GroupKind()], nil
		},
		Watch: func(gvk schema.GroupVersionKind, events <-chan event.GenericEvent) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.failNext {
				f.failNext = false
				return errors.New("boom")
			}
			f.started = append(f.started, gvk)
			f.channels[gvk] = events
			return nil
		},
		List: func(_ context.Context, gvk schema.GroupVersionKind) ([]client.Object, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.objects[gvk], nil
		},
		Rules: &RuleSet{},
		Log:   log.Log,
	}
}

func (f *fakeWatchTarget) startedKinds() []schema.GroupVersionKind {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.started)
}

func TestWatcherApplyStartsAWatchPerAvailableKind(t *testing.T) {
	f := newFakeWatchTarget()
	w := f.watcher()

	rules := []*engine.Rule{ruleFor("a", podGK), ruleFor("b", bucketGK), ruleFor("c", podGK)}
	problems, missing := w.Apply(context.Background(), rules)

	if len(problems) != 0 {
		t.Errorf("unexpected problems: %+v", problems)
	}
	if got := f.startedKinds(); !slices.Equal(got, []schema.GroupVersionKind{podGVK}) {
		t.Errorf("started = %v, want only Pod", got)
	}
	if len(missing) != 1 || missing[0].GroupKind != bucketGK {
		t.Errorf("missing = %+v, want Bucket", missing)
	}
	if got := w.Rules.Load(); len(got) != 3 {
		t.Errorf("RuleSet has %d rules, want 3", len(got))
	}
}

// TestWatcherApplyAddsOnlyNewKinds proves a changed rule set starts watches
// for the kinds it newly needs without starting a second controller for a
// kind already watched (controller-runtime refuses duplicate names, and
// it'd double the work).
func TestWatcherApplyAddsOnlyNewKinds(t *testing.T) {
	f := newFakeWatchTarget()
	w := f.watcher()
	ctx := context.Background()

	w.Apply(ctx, []*engine.Rule{ruleFor("a", podGK)})
	w.Apply(ctx, []*engine.Rule{ruleFor("a", podGK), ruleFor("s", serviceGK)})
	w.Apply(ctx, []*engine.Rule{ruleFor("s", serviceGK)})

	if got := f.startedKinds(); !slices.Equal(got, []schema.GroupVersionKind{podGVK, svcGVK}) {
		t.Errorf("started = %v, want Pod then Service, once each", got)
	}
	if got := w.Rules.Load(); len(got) != 1 || got[0].ID != "s" {
		t.Errorf("RuleSet = %+v, want only rule s", got)
	}
}

// TestWatcherApplyRescansAlreadyWatchedKinds proves that after the rule set
// changes, every object of a kind that was already watched is queued again,
// so its result reflects the new rules (a new rule can flag it, a removed
// one stops flagging it) without waiting for the object itself to change.
func TestWatcherApplyRescansAlreadyWatchedKinds(t *testing.T) {
	f := newFakeWatchTarget()
	w := f.watcher()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pod := &unstructured.Unstructured{}
	pod.SetGroupVersionKind(podGVK)
	pod.SetNamespace("default")
	pod.SetName("web")
	f.objects[podGVK] = []client.Object{pod}

	w.Apply(ctx, []*engine.Rule{ruleFor("a", podGK)})
	w.Apply(ctx, []*engine.Rule{ruleFor("a", podGK), ruleFor("b", podGK)})

	select {
	case ev := <-f.channels[podGVK]:
		if ev.Object.GetNamespace() != "default" || ev.Object.GetName() != "web" {
			t.Errorf("rescan event for %s/%s, want default/web", ev.Object.GetNamespace(), ev.Object.GetName())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no rescan event for the already-watched Pod")
	}
}

// TestWatcherApplyReportsKindsItMayNotWatch proves a kind the controller's
// RBAC doesn't cover is skipped and reported, rather than started: a
// watch without permission never syncs, and controller-runtime then stops
// the whole manager, which would let one custom rule take down every scan.
func TestWatcherApplyReportsKindsItMayNotWatch(t *testing.T) {
	f := newFakeWatchTarget()
	f.denied[serviceGK] = true
	w := f.watcher()
	ctx := context.Background()

	problems, _ := w.Apply(ctx, []*engine.Rule{ruleFor("a", podGK), ruleFor("acme/Service/x", serviceGK)})

	if got := f.startedKinds(); !slices.Equal(got, []schema.GroupVersionKind{podGVK}) {
		t.Errorf("started = %v, want only Pod", got)
	}
	if len(problems) != 1 || problems[0].RuleID != "acme/Service/x" || !strings.Contains(problems[0].Error, "permission") {
		t.Fatalf("problems = %+v, want one permission problem for acme/Service/x", problems)
	}

	// Once allowed, the next Apply picks it up.
	f.mu.Lock()
	f.denied[serviceGK] = false
	f.mu.Unlock()
	if problems, _ := w.Apply(ctx, []*engine.Rule{ruleFor("a", podGK), ruleFor("acme/Service/x", serviceGK)}); len(problems) != 0 {
		t.Errorf("unexpected problems once allowed: %+v", problems)
	}
	if got := f.startedKinds(); !slices.Equal(got, []schema.GroupVersionKind{podGVK, svcGVK}) {
		t.Errorf("started = %v, want Pod then Service", got)
	}
}

func TestWatcherApplyReportsAndRetriesAFailedWatch(t *testing.T) {
	f := newFakeWatchTarget()
	f.failNext = true
	w := f.watcher()
	ctx := context.Background()

	problems, _ := w.Apply(ctx, []*engine.Rule{ruleFor("a", podGK)})
	if len(problems) != 1 || !strings.Contains(problems[0].Error, "boom") {
		t.Fatalf("problems = %+v, want the watch error", problems)
	}
	if problems, _ := w.Apply(ctx, []*engine.Rule{ruleFor("a", podGK)}); len(problems) != 0 {
		t.Errorf("unexpected problems on retry: %+v", problems)
	}
	if got := f.startedKinds(); !slices.Equal(got, []schema.GroupVersionKind{podGVK}) {
		t.Errorf("started = %v, want Pod after the retry", got)
	}
}
