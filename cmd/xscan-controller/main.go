package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	xscan "github.com/openchack/xscan"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

func main() {
	ctrl.SetLogger(zap.New())
	entryLog := ctrl.Log.WithName("setup")

	namespaceRegex := flag.String("namespace-regex", "", "only watch namespaces whose name matches this regex; empty means watch all namespaces (cluster-scoped resources are always watched)")
	namespaceLabelSelector := flag.String("namespace-label-selector", "", "only watch namespaces whose Namespace object matches this label selector (e.g. \"team=platform,env!=prod\"); empty means no label filtering")
	apiGroupRegex := flag.String("apigroup-regex", "", "only watch resource kinds whose apiGroup matches this regex, narrowing what the loaded rules would otherwise watch; empty means watch every kind any loaded rule targets")
	exceptionsConfigMapSelector := flag.String("exceptions-configmap-selector", "", "label selector (e.g. \"xscan.openchack.com/exceptions=true\") for ConfigMaps, within -exceptions-namespace, to treat as exception/risk-acceptance sources; empty disables the exceptions feature entirely (no ConfigMap watch, no extra RBAC exercised)")
	exceptionsNamespace := flag.String("exceptions-namespace", "", "namespace to watch for exception ConfigMaps (required if -exceptions-configmap-selector is set; the Helm chart always sets this to its own release namespace, so exception ConfigMaps must live there, not in an arbitrary workload namespace)")
	rulesConfigMapSelector := flag.String("rules-configmap-selector", "", "label selector (e.g. \"xscan.openchack.com/rules=true\") for ConfigMaps, within -rules-namespace, holding custom rules to run in addition to the built-in ones; each data key is one rule file named after its rule ID with \".\" for \"/\" plus \".yaml\" (acme.Pod.require-team-label.yaml holds acme/Pod/require-team-label); empty disables custom rules (no ConfigMap watch)")
	rulesNamespace := flag.String("rules-namespace", "", "namespace to watch for rules ConfigMaps (required if -rules-configmap-selector is set; the Helm chart sets this to its own release namespace)")
	noBuiltinRules := flag.Bool("no-builtin-rules", false, "don't run the rules built into the binary, only custom rules from -rules-configmap-selector ConfigMaps")
	exceptionsAffectScore := flag.Bool("exceptions-affect-score", false, "if set, an acknowledged (exception-matched) violation still counts toward the /violations score; by default it's excluded from the score but still shown in the result list")
	checkStatus := flag.Bool("check-status", false, "also check status.atProvider, the state the provider observed, for settings a managed resource's spec leaves to a cloud default")
	reportAddr := flag.String("report-addr", ":8082", "address to serve the /violations report API on")
	healthAddr := flag.String("health-addr", ":8081", "address to serve /healthz and /readyz on")
	otelEndpoint := flag.String("otel-endpoint", "", "OTLP/HTTP Collector endpoint (host:port, no scheme) to export metrics to, e.g. \"otel-collector:4318\"; empty disables metrics entirely — no exporter is constructed, no network activity ever occurs, and xscan never has a default endpoint of its own. Point this at a Collector you run, never a project-run endpoint.")
	otelExportInterval := flag.Duration("otel-export-interval", 30*time.Second, "how often to collect and export metrics to -otel-endpoint; has no effect if -otel-endpoint is empty")
	flag.Parse()

	var nsRegex *regexp.Regexp
	if *namespaceRegex != "" {
		var err error
		nsRegex, err = regexp.Compile(*namespaceRegex)
		if err != nil {
			log.Fatalf("xscan-controller: invalid -namespace-regex: %v", err)
		}
	}

	var nsLabelSelector labels.Selector
	if *namespaceLabelSelector != "" {
		var err error
		nsLabelSelector, err = labels.Parse(*namespaceLabelSelector)
		if err != nil {
			log.Fatalf("xscan-controller: invalid -namespace-label-selector: %v", err)
		}
	}

	var groupRegex *regexp.Regexp
	if *apiGroupRegex != "" {
		var err error
		groupRegex, err = regexp.Compile(*apiGroupRegex)
		if err != nil {
			log.Fatalf("xscan-controller: invalid -apigroup-regex: %v", err)
		}
	}

	var exceptionsSelector labels.Selector
	if *exceptionsConfigMapSelector != "" {
		if *exceptionsNamespace == "" {
			log.Fatalf("xscan-controller: -exceptions-configmap-selector is set but -exceptions-namespace is empty; exception ConfigMaps must be scoped to a single namespace, not watched cluster-wide")
		}
		var err error
		exceptionsSelector, err = labels.Parse(*exceptionsConfigMapSelector)
		if err != nil {
			log.Fatalf("xscan-controller: invalid -exceptions-configmap-selector: %v", err)
		}
	}

	var rulesSelector labels.Selector
	if *rulesConfigMapSelector != "" {
		if *rulesNamespace == "" {
			log.Fatalf("xscan-controller: -rules-configmap-selector is set but -rules-namespace is empty; rules ConfigMaps must be scoped to a single namespace, not watched cluster-wide")
		}
		var err error
		rulesSelector, err = labels.Parse(*rulesConfigMapSelector)
		if err != nil {
			log.Fatalf("xscan-controller: invalid -rules-configmap-selector: %v", err)
		}
	}

	var builtin []*xscan.Rule
	if !*noBuiltinRules {
		var err error
		builtin, err = xscan.LoadRules(xscan.DefaultRules())
		if err != nil {
			log.Fatalf("xscan-controller: loading rules: %v", err)
		}
	}
	if builtin == nil && rulesSelector == nil {
		entryLog.Info("WARNING: the built-in rules are off (-no-builtin-rules) and custom rules are off (no -rules-configmap-selector), so there is nothing to check; the controller will run but report nothing")
	}

	ctx := ctrl.SetupSignalHandler()

	meterProvider, shutdownMeterProvider, err := newMeterProvider(ctx, *otelEndpoint, *otelExportInterval)
	if err != nil {
		log.Fatalf("xscan-controller: setting up OTel metrics: %v", err)
	}
	// Flush/close on the way out, whether that's SetupSignalHandler's ctx
	// being canceled (normal shutdown) or mgr.Start returning early on a
	// setup error below — either way, any metrics already collected but not
	// yet exported should still make it out rather than being silently
	// dropped. A bounded shutdown context, not ctx itself (already canceled
	// at this point in the signal-handler case), mirrors serveReport's own
	// shutdownCtx pattern.
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownMeterProvider(shutdownCtx); err != nil {
			log.Printf("xscan-controller: shutting down OTel meter provider: %v", err)
		}
	}()

	mgrOpts := ctrl.Options{
		Scheme:                 scheme.Scheme,
		HealthProbeBindAddress: *healthAddr,
	}
	// Scope the ConfigMap watch/cache to exactly -exceptions-namespace and
	// -rules-namespace (the Helm chart's own release namespace), narrowed
	// further by the label selectors: the apiserver-side watch itself only
	// ever sees ConfigMaps in those namespaces, so a ConfigMap elsewhere in
	// the cluster is never reconciled, matching label or not. This is also
	// what keeps RBAC a namespaced Role rather than a cluster-wide
	// ClusterRole permission on configmaps — see
	// charts/xscan-controller/templates/role.yaml.
	var configMapSources []configMapSource
	if exceptionsSelector != nil {
		configMapSources = append(configMapSources, configMapSource{Namespace: *exceptionsNamespace, Selector: exceptionsSelector})
	}
	if rulesSelector != nil {
		configMapSources = append(configMapSources, configMapSource{Namespace: *rulesNamespace, Selector: rulesSelector})
	}
	if len(configMapSources) > 0 {
		mgrOpts.Cache = configMapCacheOptions(configMapSources...)
	}

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), mgrOpts)
	if err != nil {
		log.Fatalf("xscan-controller: creating manager: %v", err)
	}
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		log.Fatalf("xscan-controller: adding healthz check: %v", err)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		log.Fatalf("xscan-controller: adding readyz check: %v", err)
	}

	store := NewStore()

	onResult := func(name types.NamespacedName, violations []xscan.Violation) {
		store.Set(name, violations)
		for _, v := range violations {
			fmt.Printf("[%s] %s: %s: %s\n", v.Severity, name, v.RuleID, v.Message)
		}
	}

	var exceptionStore *ExceptionStore
	if exceptionsSelector != nil {
		exceptionStore = NewExceptionStore()
		exceptionsReconciler := &ExceptionsReconciler{
			Client:   mgr.GetClient(),
			Selector: exceptionsSelector,
			OnResult: func(name types.NamespacedName, exceptions []xscan.Exception) {
				exceptionStore.Set(name, exceptions)
			},
		}
		if err := ctrl.NewControllerManagedBy(mgr).Named("exceptions-configmap").For(&corev1.ConfigMap{}).WithEventFilter(labelsMatchPredicate(exceptionsSelector)).Complete(exceptionsReconciler); err != nil {
			log.Fatalf("xscan-controller: setting up exceptions-configmap controller: %v", err)
		}
		entryLog.Info("watching exception ConfigMaps", "namespace", *exceptionsNamespace, "selector", exceptionsSelector.String())
	}

	// Registration is unconditional: when -otel-endpoint is empty,
	// meterProvider is the no-op provider (see newMeterProvider), so this
	// just creates inert instruments nobody ever observes — no need to
	// special-case "metrics disabled" here.
	meter := meterProvider.Meter("github.com/openchack/xscan/cmd/xscan-controller")
	if err := registerViolationMetrics(meter, store, exceptionStore, *exceptionsAffectScore); err != nil {
		log.Fatalf("xscan-controller: registering OTel metrics: %v", err)
	}

	watcher := newWatcher(mgr, groupRegex, &Reconciler{
		NamespaceRegex:         nsRegex,
		NamespaceLabelSelector: nsLabelSelector,
		CheckStatus:            *checkStatus,
		OnResult:               onResult,
	})

	ruleStore := NewRuleStore(builtin)
	ruleStatus := &RuleStatus{}
	planner := &rulePlanner{
		Store:   ruleStore,
		Watcher: watcher,
		Status:  ruleStatus,
		Builtin: builtin,
		Log:     ctrl.Log.WithName("rules"),
	}
	planner.Refresh(ctx)

	if len(watcher.Watched()) == 0 {
		switch {
		case builtin != nil && rulesSelector == nil:
			log.Fatal("xscan-controller: no watchable kind found in this cluster for the loaded rules (check -apigroup-regex, and that any relevant CRDs are installed)")
		case rulesSelector != nil:
			// Not fatal: custom rules may add watchable kinds once their
			// ConfigMaps are read.
			entryLog.Info("WARNING: nothing to watch yet; waiting for rules ConfigMaps", "namespace", *rulesNamespace, "selector", rulesSelector.String())
		}
	}

	if rulesSelector != nil {
		rulesReconciler := &RulesReconciler{
			Client:   mgr.GetClient(),
			Selector: rulesSelector,
			Store:    ruleStore,
			OnChange: planner.Refresh,
		}
		if err := ctrl.NewControllerManagedBy(mgr).Named("rules-configmap").For(&corev1.ConfigMap{}).WithEventFilter(labelsMatchPredicate(rulesSelector)).Complete(rulesReconciler); err != nil {
			log.Fatalf("xscan-controller: setting up rules-configmap controller: %v", err)
		}
		entryLog.Info("watching rules ConfigMaps", "namespace", *rulesNamespace, "selector", rulesSelector.String())
	}

	if err := registerRuleMetrics(meter, ruleStatus); err != nil {
		log.Fatalf("xscan-controller: registering OTel metrics: %v", err)
	}

	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		return serveReport(ctx, *reportAddr, store, exceptionStore, *exceptionsAffectScore, ruleStatus)
	})); err != nil {
		log.Fatalf("xscan-controller: adding report server: %v", err)
	}

	if err := mgr.Start(ctx); err != nil {
		log.Fatalf("xscan-controller: %v", err)
	}
}

// newWatcher returns a Watcher whose watches run on mgr: each watched kind
// gets its own controller, reconciling with a copy of base for that kind
// that reads its rules from the Watcher's RuleSet.
func newWatcher(mgr manager.Manager, groupRegex *regexp.Regexp, base *Reconciler) *Watcher {
	ruleSet := &RuleSet{}
	return &Watcher{
		Mapper:     mgr.GetRESTMapper(),
		GroupRegex: groupRegex,
		CanWatch: func(ctx context.Context, mapping *meta.RESTMapping) (bool, error) {
			return canListAndWatch(ctx, mgr.GetClient(), mapping)
		},
		Watch: func(gvk schema.GroupVersionKind, events <-chan event.GenericEvent) error {
			reconciler := &Reconciler{
				Client:                 mgr.GetClient(),
				GVK:                    gvk,
				NamespaceRegex:         base.NamespaceRegex,
				NamespaceLabelSelector: base.NamespaceLabelSelector,
				RuleSet:                ruleSet,
				CheckStatus:            base.CheckStatus,
				OnResult:               base.OnResult,
			}
			template := &unstructured.Unstructured{}
			template.SetGroupVersionKind(gvk)
			return ctrl.NewControllerManagedBy(mgr).
				Named(controllerName(gvk)).
				For(template).
				WatchesRawSource(source.Channel(events, &handler.EnqueueRequestForObject{})).
				Complete(reconciler)
		},
		List: func(ctx context.Context, gvk schema.GroupVersionKind) ([]client.Object, error) {
			return listObjects(ctx, mgr.GetClient(), gvk)
		},
		Rules: ruleSet,
		Log:   ctrl.Log.WithName("watcher"),
	}
}

// configMapSource is one namespace + label selector whose ConfigMaps a
// feature (exceptions, custom rules) reads.
type configMapSource struct {
	Namespace string
	Selector  labels.Selector
}

// configMapCacheOptions builds the cache.Options that scope the manager's
// ConfigMap watch to exactly the sources' namespaces, each narrowed by its
// selector. The cache takes one label selector per namespace and selectors
// can't be OR'd, so a namespace that two sources share with different
// selectors is cached without one; the reconcilers then re-check their own
// selector (see labelsMatchPredicate). It's a separate, pure function
// (rather than inlined in main) so the shape of the resulting options can
// be unit tested without a real cluster.
func configMapCacheOptions(sources ...configMapSource) cache.Options {
	if len(sources) == 0 {
		return cache.Options{}
	}
	namespaces := map[string]cache.Config{}
	for _, src := range sources {
		cfg, seen := namespaces[src.Namespace]
		switch {
		case !seen:
			namespaces[src.Namespace] = cache.Config{LabelSelector: src.Selector}
		case cfg.LabelSelector != nil && cfg.LabelSelector.String() != src.Selector.String():
			namespaces[src.Namespace] = cache.Config{}
		}
	}
	return cache.Options{
		ByObject: map[client.Object]cache.ByObject{
			&corev1.ConfigMap{}: {Namespaces: namespaces},
		},
	}
}

// labelsMatchPredicate passes events for objects matching selector. For an
// update it also passes when only the old object matched, so removing the
// label reaches the reconciler, which then drops what that ConfigMap
// contributed.
func labelsMatchPredicate(selector labels.Selector) predicate.Predicate {
	matches := func(obj client.Object) bool { return obj != nil && selector.Matches(labels.Set(obj.GetLabels())) }
	return predicate.Funcs{
		CreateFunc:  func(e event.CreateEvent) bool { return matches(e.Object) },
		UpdateFunc:  func(e event.UpdateEvent) bool { return matches(e.ObjectOld) || matches(e.ObjectNew) },
		DeleteFunc:  func(e event.DeleteEvent) bool { return matches(e.Object) },
		GenericFunc: func(e event.GenericEvent) bool { return matches(e.Object) },
	}
}

// controllerName is the unique controller name for a watched kind, e.g.
// "pod.core" or "bucket.s3.aws.upbound.io".
func controllerName(gvk schema.GroupVersionKind) string {
	group := gvk.Group
	if group == "" {
		group = "core"
	}
	return strings.ToLower(gvk.Kind) + "." + group
}

// listObjects lists every object of gvk from the manager's cache.
func listObjects(ctx context.Context, c client.Client, gvk schema.GroupVersionKind) ([]client.Object, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvk.GroupVersion().WithKind(gvk.Kind + "List"))
	if err := c.List(ctx, list); err != nil {
		return nil, err
	}
	objects := make([]client.Object, len(list.Items))
	for i := range list.Items {
		objects[i] = &list.Items[i]
	}
	return objects, nil
}

// serveReport runs the /violations + web UI HTTP server for the lifetime
// of ctx, shutting down gracefully when the manager cancels it.
func serveReport(ctx context.Context, addr string, store *Store, exceptions *ExceptionStore, affectScore bool, rules *RuleStatus) error {
	mux := http.NewServeMux()
	mux.Handle("/violations", violationsHandler(store, exceptions, affectScore, rules))
	mux.Handle("/", webUIHandler())
	// ReadHeaderTimeout guards against a Slowloris-style attack: without it,
	// a client that trickles request headers in slowly can tie up a
	// connection indefinitely.
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
		return nil
	}
}
