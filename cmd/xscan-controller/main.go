package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/engine"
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
	newManager := func(opts ctrl.Options) (manager.Manager, error) {
		return ctrl.NewManager(ctrl.GetConfigOrDie(), opts)
	}
	if err := run(ctrl.SetupSignalHandler(), flag.CommandLine, os.Args[1:], os.Stdout, newManager); err != nil {
		log.Fatalf("xscan-controller: %v", err)
	}
}

// run is the controller: it parses args with flags, builds the manager with
// newManager, and runs it until ctx is canceled. Each violation found is
// also printed to stdout. main passes flag.CommandLine, which already holds
// controller-runtime's -kubeconfig flag.
func run(ctx context.Context, flags *flag.FlagSet, args []string, stdout io.Writer, newManager func(ctrl.Options) (manager.Manager, error)) error {
	entryLog := ctrl.Log.WithName("setup")

	namespaceRegex := flags.String("namespace-regex", "", "only watch namespaces whose name matches this regex; empty means watch all namespaces (cluster-scoped resources are always watched)")
	namespaceLabelSelector := flags.String("namespace-label-selector", "", "only watch namespaces whose Namespace object matches this label selector (e.g. \"team=platform,env!=prod\"); empty means no label filtering")
	apiGroupRegex := flags.String("apigroup-regex", "", "only watch resource kinds whose apiGroup matches this regex, narrowing what the loaded rules would otherwise watch; empty means watch every kind any loaded rule targets")
	exceptionsConfigMapSelector := flags.String("exceptions-configmap-selector", "", "label selector (e.g. \"xscan.openchack.com/exceptions=true\") for ConfigMaps, within -exceptions-namespace, to treat as exception/risk-acceptance sources; empty disables the exceptions feature entirely (no ConfigMap watch, no extra RBAC exercised)")
	exceptionsNamespace := flags.String("exceptions-namespace", "", "namespace to watch for exception ConfigMaps (required if -exceptions-configmap-selector is set; the Helm chart always sets this to its own release namespace, so exception ConfigMaps must live there, not in an arbitrary workload namespace)")
	rulesConfigMapSelector := flags.String("rules-configmap-selector", "", "label selector (e.g. \"xscan.openchack.com/rules=true\") for ConfigMaps, within -rules-namespace, holding custom rules to run in addition to the built-in ones; each data key is one rule file named after its rule ID with \".\" for \"/\" plus \".yaml\" (acme.Pod.require-team-label.yaml holds acme/Pod/require-team-label); empty disables custom rules (no ConfigMap watch)")
	rulesNamespace := flags.String("rules-namespace", "", "namespace to watch for rules ConfigMaps (required if -rules-configmap-selector is set; the Helm chart sets this to its own release namespace)")
	noBuiltinRules := flags.Bool("no-builtin-rules", false, "don't run the rules built into the binary, only custom rules from -rules-configmap-selector ConfigMaps")
	exceptionsAffectScore := flags.Bool("exceptions-affect-score", false, "if set, an acknowledged (exception-matched) violation still counts toward the /violations score; by default it's excluded from the score but still shown in the result list")
	checkStatus := flags.Bool("check-status", false, "also check status.atProvider, the state the provider observed, for settings a managed resource's spec leaves to a cloud default")
	reportAddr := flags.String("report-addr", ":8082", "address to serve the /violations report API on")
	healthAddr := flags.String("health-addr", ":8081", "address to serve /healthz and /readyz on")
	otelEndpoint := flags.String("otel-endpoint", "", "OTLP/HTTP Collector endpoint (host:port, no scheme) to export metrics to, e.g. \"otel-collector:4318\"; empty disables metrics entirely — no exporter is constructed, no network activity ever occurs, and xscan never has a default endpoint of its own. Point this at a Collector you run, never a project-run endpoint.")
	otelExportInterval := flags.Duration("otel-export-interval", 30*time.Second, "how often to collect and export metrics to -otel-endpoint; has no effect if -otel-endpoint is empty")
	if err := flags.Parse(args); err != nil {
		return err
	}

	var nsRegex *regexp.Regexp
	if *namespaceRegex != "" {
		var err error
		nsRegex, err = regexp.Compile(*namespaceRegex)
		if err != nil {
			return fmt.Errorf("invalid -namespace-regex: %w", err)
		}
	}

	var nsLabelSelector labels.Selector
	if *namespaceLabelSelector != "" {
		var err error
		nsLabelSelector, err = labels.Parse(*namespaceLabelSelector)
		if err != nil {
			return fmt.Errorf("invalid -namespace-label-selector: %w", err)
		}
	}

	var groupRegex *regexp.Regexp
	if *apiGroupRegex != "" {
		var err error
		groupRegex, err = regexp.Compile(*apiGroupRegex)
		if err != nil {
			return fmt.Errorf("invalid -apigroup-regex: %w", err)
		}
	}

	var exceptionsSelector labels.Selector
	if *exceptionsConfigMapSelector != "" {
		if *exceptionsNamespace == "" {
			return errors.New("-exceptions-configmap-selector is set but -exceptions-namespace is empty; exception ConfigMaps must be scoped to a single namespace, not watched cluster-wide")
		}
		var err error
		exceptionsSelector, err = labels.Parse(*exceptionsConfigMapSelector)
		if err != nil {
			return fmt.Errorf("invalid -exceptions-configmap-selector: %w", err)
		}
	}

	var rulesSelector labels.Selector
	if *rulesConfigMapSelector != "" {
		if *rulesNamespace == "" {
			return errors.New("-rules-configmap-selector is set but -rules-namespace is empty; rules ConfigMaps must be scoped to a single namespace, not watched cluster-wide")
		}
		var err error
		rulesSelector, err = labels.Parse(*rulesConfigMapSelector)
		if err != nil {
			return fmt.Errorf("invalid -rules-configmap-selector: %w", err)
		}
	}

	var builtin []*engine.Rule
	if !*noBuiltinRules {
		var err error
		builtin, err = engine.LoadRules(xscan.DefaultRules())
		if err != nil {
			return fmt.Errorf("loading rules: %w", err)
		}
	}
	if builtin == nil && rulesSelector == nil {
		entryLog.Info("WARNING: the built-in rules are off (-no-builtin-rules) and custom rules are off (no -rules-configmap-selector), so there is nothing to check; the controller will run but report nothing")
	}

	meterProvider, shutdownMeterProvider, err := newMeterProvider(ctx, *otelEndpoint, *otelExportInterval)
	if err != nil {
		return fmt.Errorf("setting up OTel metrics: %w", err)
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

	mgr, err := newManager(mgrOpts)
	if err != nil {
		return fmt.Errorf("creating manager: %w", err)
	}
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		return fmt.Errorf("adding healthz check: %w", err)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		return fmt.Errorf("adding readyz check: %w", err)
	}

	store := NewStore()

	onResult := func(name types.NamespacedName, violations []engine.Violation) {
		store.Set(name, violations)
		for _, v := range violations {
			_, _ = fmt.Fprintf(stdout, "[%s] %s: %s: %s\n", v.Severity, name, v.RuleID, v.Message)
		}
	}

	var exceptionStore *ExceptionStore
	if exceptionsSelector != nil {
		exceptionStore = NewExceptionStore()
		exceptionsReconciler := &ExceptionsReconciler{
			Client:   mgr.GetClient(),
			Selector: exceptionsSelector,
			OnResult: func(name types.NamespacedName, exceptions []engine.Exception) {
				exceptionStore.Set(name, exceptions)
			},
		}
		if err := ctrl.NewControllerManagedBy(mgr).Named("exceptions-configmap").For(&corev1.ConfigMap{}).WithEventFilter(labelsMatchPredicate(exceptionsSelector)).Complete(exceptionsReconciler); err != nil {
			return fmt.Errorf("setting up exceptions-configmap controller: %w", err)
		}
		entryLog.Info("watching exception ConfigMaps", "namespace", *exceptionsNamespace, "selector", exceptionsSelector.String())
	}

	// Registration is unconditional: when -otel-endpoint is empty,
	// meterProvider is the no-op provider (see newMeterProvider), so this
	// just creates inert instruments nobody ever observes — no need to
	// special-case "metrics disabled" here.
	meter := meterProvider.Meter("github.com/openchack/xscan/cmd/xscan-controller")
	if err := registerViolationMetrics(meter, store, exceptionStore, *exceptionsAffectScore); err != nil {
		return fmt.Errorf("registering OTel metrics: %w", err)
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
			return errors.New("no watchable kind found in this cluster for the loaded rules (check -apigroup-regex, and that any relevant CRDs are installed)")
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
			return fmt.Errorf("setting up rules-configmap controller: %w", err)
		}
		entryLog.Info("watching rules ConfigMaps", "namespace", *rulesNamespace, "selector", rulesSelector.String())
	}

	if err := registerRuleMetrics(meter, ruleStatus); err != nil {
		return fmt.Errorf("registering OTel metrics: %w", err)
	}

	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		return serveReport(ctx, *reportAddr, store, exceptionStore, *exceptionsAffectScore, ruleStatus)
	})); err != nil {
		return fmt.Errorf("adding report server: %w", err)
	}

	return mgr.Start(ctx)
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
	if addr == "" {
		addr = ":http" // what http.Server.ListenAndServe uses for an empty Addr
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return serveReportOn(ctx, ln, store, exceptions, affectScore, rules)
}

// serveReportOn is serveReport on a listener that's already open, so tests
// can serve on a free port and know which one it is.
func serveReportOn(ctx context.Context, ln net.Listener, store *Store, exceptions *ExceptionStore, affectScore bool, rules *RuleStatus) error {
	mux := http.NewServeMux()
	mux.Handle("/violations", violationsHandler(store, exceptions, affectScore, rules))
	mux.Handle("/", webUIHandler())
	// ReadHeaderTimeout guards against a Slowloris-style attack: without it,
	// a client that trickles request headers in slowly can tie up a
	// connection indefinitely.
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()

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
