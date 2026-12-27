package main

import (
	"context"
	"fmt"
	"time"

	"github.com/openchack/xscan/internal/discover"
	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/memory"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/restmapper"
	"k8s.io/client-go/tools/clientcmd"
)

// clusterRequestTimeout bounds each API request, so an unreachable cluster
// fails the scan instead of hanging a CI job.
const clusterRequestTimeout = 30 * time.Second

// clusterListPageSize is how many objects each list request asks for, so a
// kind with thousands of objects is fetched in pages rather than one
// response the API server has to build in memory.
const clusterListPageSize = 500

// newClusterClient builds the discovery mapper and dynamic client cluster
// mode lists objects with, from the user's kubeconfig (KUBECONFIG or
// ~/.kube/config) and kubeContext, or the current context if that's empty.
// A variable so tests can serve a fake cluster.
var newClusterClient = func(kubeContext string) (meta.RESTMapper, dynamic.Interface, error) {
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(),
		&clientcmd.ConfigOverrides{CurrentContext: kubeContext},
	).ClientConfig()
	if err != nil {
		return nil, nil, fmt.Errorf("loading kubeconfig: %w", err)
	}
	config.Timeout = clusterRequestTimeout

	discoveryClient, err := discovery.NewDiscoveryClientForConfig(config)
	if err != nil {
		return nil, nil, err
	}
	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		return nil, nil, err
	}
	mapper := restmapper.NewDeferredDiscoveryRESTMapper(memory.NewMemCacheClient(discoveryClient))
	return mapper, dynamicClient, nil
}

// listClusterResources lists every live object of every kind rules select.
// With namespace set, only that namespace is listed and cluster-scoped
// kinds are skipped, so the scan covers exactly what's in it.
//
// A kind the cluster doesn't serve (its CRD isn't installed) is skipped.
// Any other failure, a refused or failed list or a discovery error, fails
// the whole scan: a partial result would read as "clean" for the kinds
// that weren't checked.
func listClusterResources(ctx context.Context, mapper meta.RESTMapper, client dynamic.Interface, rules []*engine.Rule, namespace string) ([]engine.Resource, error) {
	mappings, missing := discover.Targets(mapper, rules, nil)
	for _, m := range missing {
		if !meta.IsNoMatchError(m.Err) {
			return nil, fmt.Errorf("discovering %s: %w", m.GroupKind, m.Err)
		}
	}

	var resources []engine.Resource
	for _, mapping := range mappings {
		var lister dynamic.ResourceInterface = client.Resource(mapping.Resource)
		if mapping.Scope.Name() == meta.RESTScopeNameNamespace {
			// "" lists across all namespaces.
			lister = client.Resource(mapping.Resource).Namespace(namespace)
		} else if namespace != "" {
			continue
		}

		opts := metav1.ListOptions{Limit: clusterListPageSize}
		for {
			list, err := lister.List(ctx, opts)
			if err != nil {
				return nil, fmt.Errorf("listing %s: %w", mapping.GroupVersionKind, err)
			}
			for i := range list.Items {
				resources = append(resources, list.Items[i].Object)
			}
			if list.GetContinue() == "" {
				break
			}
			opts.Continue = list.GetContinue()
		}
	}
	return resources, nil
}
