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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"
)

func main() {
	ctrl.SetLogger(zap.New())
	entryLog := ctrl.Log.WithName("setup")

	namespaceRegex := flag.String("namespace-regex", "", "only watch namespaces whose name matches this regex; empty means watch all namespaces")
	namespaceLabelSelector := flag.String("namespace-label-selector", "", "only watch namespaces whose Namespace object matches this label selector (e.g. \"team=platform,env!=prod\"); empty means no label filtering")
	apiGroupRegex := flag.String("apigroup-regex", "", "only watch resource kinds whose apiGroup matches this regex, narrowing what the loaded rules would otherwise watch; empty means watch every kind any loaded rule targets")
	exceptionsConfigMapSelector := flag.String("exceptions-configmap-selector", "", "label selector (e.g. \"xscan.openchack.com/exceptions=true\") for ConfigMaps, within -exceptions-namespace, to treat as exception/risk-acceptance sources; empty disables the exceptions feature entirely (no ConfigMap watch, no extra RBAC exercised)")
	exceptionsNamespace := flag.String("exceptions-namespace", "", "namespace to watch for exception ConfigMaps (required if -exceptions-configmap-selector is set; the Helm chart always sets this to its own release namespace, so exception ConfigMaps must live there, not in an arbitrary workload namespace)")
	exceptionsAffectScore := flag.Bool("exceptions-affect-score", false, "if set, an acknowledged (exception-matched) violation still counts toward the /violations score; by default it's excluded from the score but still shown in the result list")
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

	rules, err := xscan.LoadRules(xscan.DefaultRules())
	if err != nil {
		log.Fatalf("xscan-controller: loading rules: %v", err)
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
	if exceptionsSelector != nil {
		// Scope the ConfigMap watch/cache to exactly -exceptions-namespace
		// (the Helm chart's own release namespace), narrowed further by
		// the label selector: the apiserver-side watch itself only ever
		// sees ConfigMaps in that one namespace, so a ConfigMap elsewhere
		// in the cluster is never reconciled, matching label or not. This
		// is also what keeps RBAC a namespaced Role rather than a
		// cluster-wide ClusterRole permission on configmaps — see
		// charts/xscan-controller/templates/role.yaml.
		mgrOpts.Cache = configMapCacheOptions(*exceptionsNamespace, exceptionsSelector)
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
			Client: mgr.GetClient(),
			OnResult: func(name types.NamespacedName, exceptions []xscan.Exception) {
				exceptionStore.Set(name, exceptions)
			},
		}
		if err := ctrl.NewControllerManagedBy(mgr).Named("exceptions-configmap").For(&corev1.ConfigMap{}).Complete(exceptionsReconciler); err != nil {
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

	gvks := discoverWatchGVKs(mgr.GetRESTMapper(), rules, groupRegex, entryLog)
	if len(gvks) == 0 {
		log.Fatal("xscan-controller: no watchable kind found in this cluster for the loaded rules (check -apigroup-regex, and that any relevant CRDs are installed)")
	}

	for _, gvk := range gvks {
		reconciler := &Reconciler{
			Client:                 mgr.GetClient(),
			GVK:                    gvk,
			NamespaceRegex:         nsRegex,
			NamespaceLabelSelector: nsLabelSelector,
			Rules:                  rules,
			OnResult:               onResult,
		}

		template := &unstructured.Unstructured{}
		template.SetGroupVersionKind(gvk)

		group := gvk.Group
		if group == "" {
			group = "core"
		}
		name := strings.ToLower(gvk.Kind) + "." + group

		if err := ctrl.NewControllerManagedBy(mgr).Named(name).For(template).Complete(reconciler); err != nil {
			log.Fatalf("xscan-controller: setting up controller for %s: %v", gvk, err)
		}
		entryLog.Info("watching", "gvk", gvk)
	}

	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		return serveReport(ctx, *reportAddr, store, exceptionStore, *exceptionsAffectScore)
	})); err != nil {
		log.Fatalf("xscan-controller: adding report server: %v", err)
	}

	if err := mgr.Start(ctx); err != nil {
		log.Fatalf("xscan-controller: %v", err)
	}
}

// configMapCacheOptions builds the cache.Options that scope the manager's
// ConfigMap watch to exactly namespace, further narrowed by selector. It's
// a separate, pure function (rather than inlined in main) so the shape of
// the resulting options can be unit tested without a real cluster.
func configMapCacheOptions(namespace string, selector labels.Selector) cache.Options {
	return cache.Options{
		ByObject: map[client.Object]cache.ByObject{
			&corev1.ConfigMap{}: {
				Namespaces: map[string]cache.Config{
					namespace: {LabelSelector: selector},
				},
			},
		},
	}
}

// serveReport runs the /violations + web UI HTTP server for the lifetime
// of ctx, shutting down gracefully when the manager cancels it.
func serveReport(ctx context.Context, addr string, store *Store, exceptions *ExceptionStore, affectScore bool) error {
	mux := http.NewServeMux()
	mux.Handle("/violations", violationsHandler(store, exceptions, affectScore))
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
