package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"maps"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/engine"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	toolscache "k8s.io/client-go/tools/cache"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/cache/informertest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/manager"
)

// offlineCluster builds real managers for run that never reach an API
// server: the RESTMapper, client and cache are all fakes, and the
// metrics server is off. It records the options run asked for.
type offlineCluster struct {
	mapper meta.RESTMapper
	client client.Client
	cache  *notifyingCache

	opts ctrl.Options
}

// newOfflineCluster serves the given kinds, holds objs, and answers yes
// to every SelfSubjectAccessReview unless denied is set.
func newOfflineCluster(t *testing.T, kinds []schema.GroupVersionKind, denied bool, objs ...client.Object) *offlineCluster {
	t.Helper()
	var versions []schema.GroupVersion
	for _, gvk := range kinds {
		versions = append(versions, gvk.GroupVersion())
	}
	mapper := meta.NewDefaultRESTMapper(versions)
	for _, gvk := range kinds {
		mapper.Add(gvk, meta.RESTScopeNamespace)
	}
	c := fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(objs...).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if review, ok := obj.(*authorizationv1.SelfSubjectAccessReview); ok {
				review.Status.Allowed = !denied
				return nil
			}
			return c.Create(ctx, obj, opts...)
		},
	}).Build()
	return &offlineCluster{mapper: mapper, client: c, cache: newNotifyingCache()}
}

func (c *offlineCluster) newManager(opts ctrl.Options) (manager.Manager, error) {
	c.opts = opts
	opts.Metrics.BindAddress = "0"
	opts.MapperProvider = func(*rest.Config, *http.Client) (meta.RESTMapper, error) { return c.mapper, nil }
	opts.NewClient = func(*rest.Config, client.Options) (client.Client, error) { return c.client, nil }
	opts.NewCache = func(*rest.Config, cache.Options) (cache.Cache, error) { return c.cache, nil }
	// Each test builds its own manager with the same controller names.
	skip := true
	opts.Controller.SkipNameValidation = &skip
	return ctrl.NewManager(&rest.Config{Host: "https://127.0.0.1:1"}, opts)
}

// notifyingCache is informertest.FakeInformers, safe for the manager's
// concurrent use, that reports each kind a controller starts watching.
type notifyingCache struct {
	mu sync.Mutex
	*informertest.FakeInformers
	watching chan schema.GroupVersionKind
}

func newNotifyingCache() *notifyingCache {
	return &notifyingCache{
		FakeInformers: &informertest.FakeInformers{Scheme: scheme.Scheme},
		watching:      make(chan schema.GroupVersionKind, 16),
	}
}

func (c *notifyingCache) GetInformer(ctx context.Context, obj client.Object, opts ...cache.InformerGetOption) (cache.Informer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	informer, err := c.FakeInformers.GetInformer(ctx, obj, opts...)
	if err != nil {
		return nil, err
	}
	gvks, _, err := scheme.Scheme.ObjectKinds(obj)
	if err != nil {
		return nil, err
	}
	return &notifyingInformer{Informer: informer, gvk: gvks[0], mu: &c.mu, watching: c.watching}, nil
}

// add sends obj, of kind gvk, to the controllers watching that kind.
func (c *notifyingCache) add(t *testing.T, gvk schema.GroupVersionKind, obj client.Object) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	informer, err := c.FakeInformerForKind(t.Context(), gvk)
	if err != nil {
		t.Fatal(err)
	}
	informer.Add(obj)
}

// notifyingInformer reports to watching once a handler is added. The fake
// informer it wraps isn't safe for concurrent use, and two controllers can
// share one (exceptions and rules both watch ConfigMaps), so it takes the
// cache's lock.
type notifyingInformer struct {
	cache.Informer
	gvk      schema.GroupVersionKind
	mu       *sync.Mutex
	watching chan<- schema.GroupVersionKind
}

func (i *notifyingInformer) AddEventHandlerWithOptions(h toolscache.ResourceEventHandler, opts toolscache.HandlerOptions) (toolscache.ResourceEventHandlerRegistration, error) {
	i.mu.Lock()
	reg, err := i.Informer.AddEventHandlerWithOptions(h, opts)
	i.mu.Unlock()
	select {
	case i.watching <- i.gvk:
	default: // nobody is waiting for this kind
	}
	return reg, err
}

// lineWriter collects what run prints, one line per violation, and sends
// the first line containing want to found. It never blocks the writer.
type lineWriter struct {
	want  string
	found chan string

	mu  sync.Mutex
	buf strings.Builder
}

func newLineWriter(want string) *lineWriter {
	return &lineWriter{want: want, found: make(chan string, 1)}
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for line := range strings.Lines(string(p)) {
		if strings.Contains(line, w.want) {
			select {
			case w.found <- strings.TrimSuffix(line, "\n"):
			default:
			}
		}
	}
	return len(p), nil
}

// offlineArgs keeps run's servers off the default ports.
var offlineArgs = []string{"-health-addr=0", "-report-addr=127.0.0.1:0"}

func newFlagSet() *flag.FlagSet {
	fs := flag.NewFlagSet("xscan-controller", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func latestPod(namespace, name string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "nginx:latest"}}},
	}
}

func receive[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(30 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		return *new(T)
	}
}

func TestRunRejectsBadFlags(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "unknown flag", args: []string{"-no-such-flag"}, wantErr: "flag provided but not defined"},
		{name: "namespace regex", args: []string{"-namespace-regex=("}, wantErr: "invalid -namespace-regex"},
		{name: "namespace label selector", args: []string{"-namespace-label-selector=a b"}, wantErr: "invalid -namespace-label-selector"},
		{name: "apigroup regex", args: []string{"-apigroup-regex=["}, wantErr: "invalid -apigroup-regex"},
		{
			name:    "exceptions selector without namespace",
			args:    []string{"-exceptions-configmap-selector=a=b"},
			wantErr: "-exceptions-configmap-selector is set but -exceptions-namespace is empty",
		},
		{
			name:    "exceptions selector",
			args:    []string{"-exceptions-configmap-selector=a b", "-exceptions-namespace=xscan"},
			wantErr: "invalid -exceptions-configmap-selector",
		},
		{
			name:    "rules selector without namespace",
			args:    []string{"-rules-configmap-selector=a=b"},
			wantErr: "-rules-configmap-selector is set but -rules-namespace is empty",
		},
		{
			name:    "rules selector",
			args:    []string{"-rules-configmap-selector=a b", "-rules-namespace=xscan"},
			wantErr: "invalid -rules-configmap-selector",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newManager := func(ctrl.Options) (manager.Manager, error) {
				t.Error("run built a manager despite the bad flag")
				return nil, errors.New("unexpected")
			}
			err := run(t.Context(), newFlagSet(), tt.args, io.Discard, newManager)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("run() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// TestRunManagerOptions checks the options run builds the manager with:
// the health address, and a ConfigMap cache scoped to the namespaces of
// the features that read ConfigMaps.
func TestRunManagerOptions(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		wantHealthAddr string
		wantNamespaces []string
	}{
		{name: "defaults", wantHealthAddr: ":8081"},
		{name: "health address", args: []string{"-health-addr=127.0.0.1:9000"}, wantHealthAddr: "127.0.0.1:9000"},
		{
			name: "exceptions and rules ConfigMaps",
			args: []string{
				"-exceptions-configmap-selector=x=1", "-exceptions-namespace=team-a",
				"-rules-configmap-selector=r=1", "-rules-namespace=xscan",
			},
			wantHealthAddr: ":8081",
			wantNamespaces: []string{"team-a", "xscan"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got ctrl.Options
			newManager := func(opts ctrl.Options) (manager.Manager, error) {
				got = opts
				return nil, errors.New("no cluster")
			}
			err := run(t.Context(), newFlagSet(), tt.args, io.Discard, newManager)
			if err == nil || err.Error() != "creating manager: no cluster" {
				t.Fatalf("run() error = %v, want the manager error, wrapped", err)
			}
			if got.HealthProbeBindAddress != tt.wantHealthAddr {
				t.Errorf("HealthProbeBindAddress = %q, want %q", got.HealthProbeBindAddress, tt.wantHealthAddr)
			}
			var namespaces []string
			for obj, byObj := range got.Cache.ByObject {
				if _, ok := obj.(*corev1.ConfigMap); ok {
					namespaces = slices.Sorted(maps.Keys(byObj.Namespaces))
				}
			}
			if !slices.Equal(namespaces, tt.wantNamespaces) {
				t.Errorf("ConfigMap cache namespaces = %v, want %v", namespaces, tt.wantNamespaces)
			}
		})
	}
}

// TestRunNeedsSomethingToWatch: with only the built-in rules, the
// controller refuses to start if the cluster serves none of their kinds,
// or it may not watch any of them. With custom rules it waits for their
// ConfigMaps instead. Otherwise it starts, whichever features are on.
func TestRunNeedsSomethingToWatch(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		kinds   []schema.GroupVersionKind
		denied  bool
		wantErr string
	}{
		{name: "no served kind", wantErr: "no watchable kind found"},
		{name: "no permission", kinds: []schema.GroupVersionKind{PodGVK}, denied: true, wantErr: "no watchable kind found"},
		{name: "apigroup regex excludes every kind", args: []string{"-apigroup-regex=^nothing$"}, kinds: []schema.GroupVersionKind{PodGVK}, wantErr: "no watchable kind found"},
		{name: "custom rules may add kinds", args: []string{"-rules-configmap-selector=r=1", "-rules-namespace=xscan"}},
		{name: "no rules at all", args: []string{"-no-builtin-rules"}},
		{
			name:  "Pods, with exceptions and rules ConfigMaps",
			args:  []string{"-exceptions-configmap-selector=x=1", "-exceptions-namespace=xscan", "-rules-configmap-selector=r=1", "-rules-namespace=xscan"},
			kinds: []schema.GroupVersionKind{PodGVK},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cluster := newOfflineCluster(t, tt.kinds, tt.denied)
			// Canceled up front: a run that gets past its checks starts the
			// manager and returns as soon as it has stopped again.
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			err := run(ctx, newFlagSet(), append(tt.args, offlineArgs...), io.Discard, cluster.newManager)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Errorf("run() error = %v, want nil", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Errorf("run() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

// TestRunReportsViolations runs the whole controller against an offline
// cluster: a Pod using the latest tag is reconciled and its violation
// printed, and run returns cleanly once its context is canceled.
func TestRunReportsViolations(t *testing.T) {
	pod := latestPod("default", "nginx")
	cluster := newOfflineCluster(t, []schema.GroupVersionKind{PodGVK}, false, pod)
	out := newLineWriter("kubernetes/Pod/no-latest-tag")

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- run(ctx, newFlagSet(), offlineArgs, out, cluster.newManager) }()

	for watching := false; !watching; {
		select {
		case gvk := <-cluster.cache.watching:
			watching = gvk == PodGVK
		case err := <-done:
			t.Fatalf("run() returned %v before watching Pods", err)
		case <-time.After(30 * time.Second):
			t.Fatal("timed out waiting for a controller to watch Pods")
		}
	}
	cluster.cache.add(t, PodGVK, pod)

	line := receive(t, out.found, "the no-latest-tag violation to be printed")
	if want := "[medium] default/nginx: kubernetes/Pod/no-latest-tag: "; !strings.HasPrefix(line, want) {
		t.Errorf("printed %q, want a line starting %q", line, want)
	}

	cancel()
	if err := receive(t, done, "run to return"); err != nil {
		t.Errorf("run() error = %v, want nil after cancel", err)
	}
}

// TestNewWatcher runs a Watcher from newWatcher on an offline manager.
// Applying the rules again rescans the kinds already watched: the objects
// are listed from the manager's client and reconciled, one at a time, with
// the base reconciler's settings and the Watcher's current rules.
func TestNewWatcher(t *testing.T) {
	all, err := engine.LoadRules(xscan.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	var rules []*engine.Rule
	for _, r := range all {
		if r.ID == "kubernetes/Pod/no-latest-tag" {
			rules = append(rules, r)
		}
	}

	// default/nginx is listed, and so reconciled, first; the base
	// reconciler's namespace filter must skip it.
	cluster := newOfflineCluster(t, []schema.GroupVersionKind{PodGVK}, false, latestPod("default", "nginx"), latestPod("prod", "nginx"))
	mgr, err := cluster.newManager(ctrl.Options{Scheme: scheme.Scheme, HealthProbeBindAddress: "0"})
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		name       types.NamespacedName
		violations []engine.Violation
	}
	results := make(chan result, 16)
	w := newWatcher(mgr, regexp.MustCompile("^$"), &Reconciler{
		NamespaceRegex: regexp.MustCompile("^prod$"),
		OnResult: func(name types.NamespacedName, violations []engine.Violation) {
			results <- result{name, violations}
		},
	})
	if w.GroupRegex.String() != "^$" {
		t.Errorf("GroupRegex = %v, want the one passed in", w.GroupRegex)
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- mgr.Start(ctx) }()

	if problems, _ := w.Apply(ctx, rules); len(problems) != 0 {
		t.Fatalf("first Apply problems = %+v, want none", problems)
	}
	if got := w.Watched(); !slices.Equal(got, []schema.GroupVersionKind{PodGVK}) {
		t.Fatalf("Watched() = %v, want [%v]", got, PodGVK)
	}
	w.Apply(ctx, rules) // rescans Pods

	got := receive(t, results, "the rescanned Pod's result")
	if want := (types.NamespacedName{Namespace: "prod", Name: "nginx"}); got.name != want {
		t.Errorf("result for %v, want %v", got.name, want)
	}
	if len(got.violations) != 1 || got.violations[0].RuleID != "kubernetes/Pod/no-latest-tag" {
		t.Errorf("violations = %+v, want one kubernetes/Pod/no-latest-tag", got.violations)
	}

	cancel()
	if err := receive(t, done, "the manager to stop"); err != nil {
		t.Errorf("mgr.Start() error = %v", err)
	}
}

// TestConfigMapCacheOptionsScopesToExactlyOneNamespace proves the
// ConfigMap watch is scoped to exactly -exceptions-namespace (the Helm
// chart's own release namespace), not cluster-wide — the apiserver-side
// watch itself excludes every other namespace, which is what lets exception
// ConfigMaps' RBAC be a namespaced Role rather than a cluster-wide
// ClusterRole permission on configmaps (see
// charts/xscan-controller/templates/role.yaml).
func TestConfigMapCacheOptionsScopesToExactlyOneNamespace(t *testing.T) {
	sel, err := labels.Parse("xscan.openchack.com/exceptions=true")
	if err != nil {
		t.Fatalf("parsing label selector: %v", err)
	}

	opts := configMapCacheOptions(configMapSource{Namespace: "xscan-system", Selector: sel})

	byObj := configMapByObject(t, opts)

	if len(byObj.Namespaces) != 1 {
		t.Fatalf("expected exactly 1 namespace configured, got %d: %+v", len(byObj.Namespaces), byObj.Namespaces)
	}

	cfg, ok := byObj.Namespaces["xscan-system"]
	if !ok {
		t.Fatalf("expected the configured namespace to be %q, got %+v", "xscan-system", byObj.Namespaces)
	}
	if cfg.LabelSelector == nil || cfg.LabelSelector.String() != sel.String() {
		t.Errorf("LabelSelector = %v, want %v", cfg.LabelSelector, sel)
	}

	// ByObject.Label (the cluster-wide-selector field) must stay unset:
	// using Namespaces is what makes this namespace-scoped rather than
	// "every namespace, filtered by label".
	if byObj.Label != nil {
		t.Errorf("expected ByObject.Label to be unset when scoping by namespace, got %v", byObj.Label)
	}
}

// configMapByObject finds the ConfigMap entry of opts.ByObject.
// map[client.Object]cache.ByObject can't be looked up with a freshly
// allocated &corev1.ConfigMap{} key (interface equality for a pointer type
// compares pointer identity, not pointee value), so find the entry by
// type-asserting the key instead.
func configMapByObject(t *testing.T, opts cache.Options) cache.ByObject {
	t.Helper()
	var byObj cache.ByObject
	found := 0
	for obj, cfg := range opts.ByObject {
		if _, ok := obj.(*corev1.ConfigMap); ok {
			byObj = cfg
			found++
		}
	}
	if found != 1 {
		t.Fatalf("expected exactly one *corev1.ConfigMap entry in ByObject, found %d: %+v", found, opts.ByObject)
	}
	return byObj
}

// TestConfigMapCacheOptionsSharedNamespaceWidensToTheNamespace covers
// exceptions and rules ConfigMaps living in the same namespace under
// different labels. The cache takes one label selector per namespace and
// selectors can't be OR'd, so the namespace is cached without one, and
// each reconciler re-checks its own selector (ExceptionsReconciler.Selector,
// RulesReconciler.Selector). It must still never widen beyond the
// namespace.
func TestConfigMapCacheOptionsSharedNamespaceWidensToTheNamespace(t *testing.T) {
	exc := labels.SelectorFromSet(labels.Set{"xscan.openchack.com/exceptions": "true"})
	rules := labels.SelectorFromSet(labels.Set{"xscan.openchack.com/rules": "true"})

	byObj := configMapByObject(t, configMapCacheOptions(
		configMapSource{Namespace: "xscan", Selector: exc},
		configMapSource{Namespace: "xscan", Selector: rules},
	))

	if len(byObj.Namespaces) != 1 {
		t.Fatalf("expected exactly 1 namespace, got %+v", byObj.Namespaces)
	}
	cfg, ok := byObj.Namespaces["xscan"]
	if !ok {
		t.Fatalf("expected namespace xscan, got %+v", byObj.Namespaces)
	}
	if cfg.LabelSelector != nil && !cfg.LabelSelector.Empty() {
		t.Errorf("LabelSelector = %v, want none (both selectors' ConfigMaps must be cached)", cfg.LabelSelector)
	}
}

func TestConfigMapCacheOptionsSeparateNamespacesKeepTheirSelectors(t *testing.T) {
	exc := labels.SelectorFromSet(labels.Set{"xscan.openchack.com/exceptions": "true"})
	rules := labels.SelectorFromSet(labels.Set{"xscan.openchack.com/rules": "true"})

	byObj := configMapByObject(t, configMapCacheOptions(
		configMapSource{Namespace: "team-a", Selector: exc},
		configMapSource{Namespace: "xscan", Selector: rules},
	))

	if len(byObj.Namespaces) != 2 {
		t.Fatalf("expected 2 namespaces, got %+v", byObj.Namespaces)
	}
	if got := byObj.Namespaces["team-a"].LabelSelector; got == nil || got.String() != exc.String() {
		t.Errorf("team-a selector = %v, want %v", got, exc)
	}
	if got := byObj.Namespaces["xscan"].LabelSelector; got == nil || got.String() != rules.String() {
		t.Errorf("xscan selector = %v, want %v", got, rules)
	}
}

func TestConfigMapCacheOptionsNoSourcesLeavesConfigMapsUncached(t *testing.T) {
	if opts := configMapCacheOptions(); len(opts.ByObject) != 0 {
		t.Errorf("expected no ByObject entries, got %+v", opts.ByObject)
	}
}

func TestLabelsMatchPredicate(t *testing.T) {
	selector := labels.SelectorFromSet(labels.Set{"xscan.openchack.com/rules": "true"})
	matching := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"xscan.openchack.com/rules": "true"}}}
	other := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "web"}}}

	p := labelsMatchPredicate(selector)
	tests := []struct {
		name string
		got  bool
		want bool
	}{
		{name: "create matching", got: p.Create(event.CreateEvent{Object: matching}), want: true},
		{name: "create other", got: p.Create(event.CreateEvent{Object: other}), want: false},
		{name: "create nil", got: p.Create(event.CreateEvent{}), want: false},
		{name: "update still matching", got: p.Update(event.UpdateEvent{ObjectOld: matching, ObjectNew: matching}), want: true},
		{name: "update label added", got: p.Update(event.UpdateEvent{ObjectOld: other, ObjectNew: matching}), want: true},
		{name: "update label removed", got: p.Update(event.UpdateEvent{ObjectOld: matching, ObjectNew: other}), want: true},
		{name: "update never matching", got: p.Update(event.UpdateEvent{ObjectOld: other, ObjectNew: other}), want: false},
		{name: "delete matching", got: p.Delete(event.DeleteEvent{Object: matching}), want: true},
		{name: "delete other", got: p.Delete(event.DeleteEvent{Object: other}), want: false},
		{name: "generic matching", got: p.Generic(event.GenericEvent{Object: matching}), want: true},
		{name: "generic other", got: p.Generic(event.GenericEvent{Object: other}), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("predicate = %v, want %v", tt.got, tt.want)
			}
		})
	}
}

func TestControllerName(t *testing.T) {
	tests := []struct {
		gvk  schema.GroupVersionKind
		want string
	}{
		{gvk: PodGVK, want: "pod.core"},
		{gvk: schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"}, want: "deployment.apps"},
		{gvk: schema.GroupVersionKind{Group: "s3.aws.upbound.io", Version: "v1beta1", Kind: "Bucket"}, want: "bucket.s3.aws.upbound.io"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := controllerName(tt.gvk); got != tt.want {
				t.Errorf("controllerName(%v) = %q, want %q", tt.gvk, got, tt.want)
			}
		})
	}
}

func TestListObjects(t *testing.T) {
	objs := []client.Object{
		latestPod("default", "a"),
		latestPod("prod", "b"),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: "not-a-pod"}},
	}
	tests := []struct {
		name    string
		client  client.Client
		want    []string
		wantErr bool
	}{
		{
			name:   "every object of the kind",
			client: fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(objs...).Build(),
			want:   []string{"default/a", "prod/b"},
		},
		{
			name:   "none",
			client: fake.NewClientBuilder().WithScheme(scheme.Scheme).Build(),
		},
		{
			name: "list error",
			client: fake.NewClientBuilder().WithScheme(scheme.Scheme).WithInterceptorFuncs(interceptor.Funcs{
				List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
					return errors.New("forbidden")
				},
			}).Build(),
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := listObjects(t.Context(), tt.client, PodGVK)
			if (err != nil) != tt.wantErr {
				t.Fatalf("listObjects() error = %v, wantErr %v", err, tt.wantErr)
			}
			var names []string
			for _, obj := range got {
				if gvk := obj.GetObjectKind().GroupVersionKind(); gvk != PodGVK {
					t.Errorf("%s/%s has kind %v, want %v", obj.GetNamespace(), obj.GetName(), gvk, PodGVK)
				}
				names = append(names, obj.GetNamespace()+"/"+obj.GetName())
			}
			slices.Sort(names)
			if !slices.Equal(names, tt.want) {
				t.Errorf("listObjects() = %v, want %v", names, tt.want)
			}
		})
	}
}

// TestServeReportOn serves the report on a free port: /violations is the
// JSON report, every other path the web UI, and canceling ctx shuts the
// server down.
func TestServeReportOn(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore()
	store.Set(types.NamespacedName{Namespace: "default", Name: "nginx"}, []engine.Violation{{RuleID: "kubernetes/Pod/no-latest-tag", Severity: "medium"}})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- serveReportOn(ctx, ln, store, nil, false, &RuleStatus{}) }()

	base := "http://" + ln.Addr().String()
	tests := []struct {
		path            string
		wantContentType string
		wantBody        string
	}{
		{path: "/violations", wantContentType: "application/json", wantBody: `"ruleId":"kubernetes/Pod/no-latest-tag"`},
		{path: "/", wantContentType: "text/html; charset=utf-8", wantBody: string(xscan.WebUIIndexHTML)},
		{path: "/some/page", wantContentType: "text/html; charset=utf-8", wantBody: string(xscan.WebUIIndexHTML)},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			resp, err := http.Get(base + tt.path)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Errorf("status = %d, want 200", resp.StatusCode)
			}
			if got := resp.Header.Get("Content-Type"); got != tt.wantContentType {
				t.Errorf("Content-Type = %q, want %q", got, tt.wantContentType)
			}
			if !strings.Contains(string(body), tt.wantBody) {
				t.Errorf("body = %.200s, want it to contain %.200s", body, tt.wantBody)
			}
		})
	}

	cancel()
	if err := receive(t, done, "the server to shut down"); err != nil {
		t.Errorf("serveReportOn() error = %v, want nil after cancel", err)
	}
	if resp, err := http.Get(base + "/violations"); err == nil {
		_ = resp.Body.Close()
		t.Error("the server still answers after shutting down")
	}
}

func TestServeReport(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Close()

	tests := []struct {
		name    string
		serve   func() error
		wantErr bool
	}{
		{
			name:    "address that can't be listened on",
			serve:   func() error { return serveReport(t.Context(), "127.0.0.1:-1", NewStore(), nil, false, &RuleStatus{}) },
			wantErr: true,
		},
		{
			name:  "shuts down when ctx is canceled",
			serve: func() error { return serveReport(canceled, "127.0.0.1:0", NewStore(), nil, false, &RuleStatus{}) },
		},
		{
			name:    "listener fails",
			serve:   func() error { return serveReportOn(t.Context(), closed, NewStore(), nil, false, &RuleStatus{}) },
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.serve(); (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
