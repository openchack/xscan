package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cucumber/godog"
	"github.com/openchack/xscan/internal/engine"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	clienttesting "k8s.io/client-go/testing"
)

// fakeCluster is what the cluster steps build up: the objects the fake API
// server holds, which list calls it refuses, and what xscan asked it for.
// newClusterClient is swapped for one that serves this state, so cluster
// scenarios never need a real kubeconfig.
type fakeCluster struct {
	objects      []runtime.Object
	scopes       map[schema.GroupVersionKind]meta.RESTScope
	listKinds    map[schema.GroupVersionResource]string
	denied       []string // resource plurals whose list is forbidden
	client       *dynamicfake.FakeDynamicClient
	usedContext  string
	clientCalled bool
}

func registerClusterSteps(ctx *godog.ScenarioContext, s *scenarioState) {
	s.cluster = &fakeCluster{
		scopes:    map[schema.GroupVersionKind]meta.RESTScope{},
		listKinds: map[schema.GroupVersionResource]string{},
	}

	previous := newClusterClient
	newClusterClient = s.cluster.newClient
	ctx.After(func(c context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		newClusterClient = previous
		return c, err
	})

	ctx.Given(`^the cluster has objects:$`, s.cluster.hasObjects)
	ctx.Given(`^the cluster denies listing "([^"]*)"$`, s.cluster.deniesListing)
	ctx.Then(`^xscan should not have listed "([^"]*)"$`, s.cluster.shouldNotHaveListed)
	ctx.Then(`^xscan should not have contacted the cluster$`, s.cluster.shouldNotHaveContacted)
	ctx.Then(`^xscan should have listed "([^"]*)" only in namespace "([^"]*)"$`, s.cluster.shouldHaveListedOnlyIn)
	ctx.Then(`^the kube context used should be "([^"]*)"$`, s.cluster.contextShouldBe)
}

// hasObjects registers every document in content with the fake API server,
// and its kind with the fake discovery (RESTMapper): namespaced if the
// object has a namespace, cluster-scoped otherwise. A kind no object uses is
// therefore "not installed", like a CRD missing from a real cluster.
func (f *fakeCluster) hasObjects(content *godog.DocString) error {
	resources, err := engine.ParseResources([]byte(content.Content))
	if err != nil {
		return err
	}
	for _, res := range resources {
		// Round-trip through JSON so numbers are int64/float64, as the
		// real API server returns them (yaml.v3 gives int, which
		// unstructured's deep copy rejects).
		data, err := json.Marshal(res)
		if err != nil {
			return err
		}
		obj := &unstructured.Unstructured{}
		if err := obj.UnmarshalJSON(data); err != nil {
			return err
		}

		gvk := obj.GroupVersionKind()
		scope := meta.RESTScopeRoot
		if obj.GetNamespace() != "" {
			scope = meta.RESTScopeNamespace
		}
		f.scopes[gvk] = scope
		gvr, _ := meta.UnsafeGuessKindToResource(gvk)
		f.listKinds[gvr] = gvk.Kind + "List"
		f.objects = append(f.objects, obj)
	}
	return nil
}

func (f *fakeCluster) deniesListing(resource string) error {
	f.denied = append(f.denied, resource)
	return nil
}

func (f *fakeCluster) newClient(kubeContext string) (meta.RESTMapper, dynamic.Interface, error) {
	f.clientCalled = true
	f.usedContext = kubeContext
	f.client = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), f.listKinds, f.objects...)
	for _, resource := range f.denied {
		resource := resource
		f.client.PrependReactor("list", resource, func(action clienttesting.Action) (bool, runtime.Object, error) {
			gr := action.GetResource().GroupResource()
			return true, nil, apierrors.NewForbidden(gr, "", fmt.Errorf("user cannot list %s", resource))
		})
	}
	return f.mapper(), f.client, nil
}

// mapper is the fake discovery. DefaultRESTMapper only resolves a lookup
// that names no version against the group-versions it was built with, so
// every registered one is passed in.
func (f *fakeCluster) mapper() meta.RESTMapper {
	var groupVersions []schema.GroupVersion
	for gvk := range f.scopes {
		groupVersions = append(groupVersions, gvk.GroupVersion())
	}
	mapper := meta.NewDefaultRESTMapper(groupVersions)
	for gvk, scope := range f.scopes {
		mapper.Add(gvk, scope)
	}
	return mapper
}

// shouldNotHaveListed takes a resource plural ("pods"), or a plural and
// group ("providerconfigs.azure.upbound.io") to tell apart kinds that share
// a name.
func (f *fakeCluster) shouldNotHaveListed(resource string) error {
	if f.client == nil {
		return nil
	}
	plural, group, grouped := strings.Cut(resource, ".")
	for _, action := range f.client.Actions() {
		gvr := action.GetResource()
		if action.GetVerb() == "list" && gvr.Resource == plural && (!grouped || gvr.Group == group) {
			return fmt.Errorf("xscan listed %q, but no rule selects that kind", resource)
		}
	}
	return nil
}

func (f *fakeCluster) shouldNotHaveContacted() error {
	if f.clientCalled {
		return fmt.Errorf("xscan built a cluster client, want it to fail first")
	}
	return nil
}

func (f *fakeCluster) shouldHaveListedOnlyIn(resource, namespace string) error {
	if f.client == nil {
		return fmt.Errorf("xscan never built a cluster client")
	}
	listed := false
	for _, action := range f.client.Actions() {
		if action.GetVerb() != "list" || action.GetResource().Resource != resource {
			continue
		}
		if action.GetNamespace() != namespace {
			return fmt.Errorf("xscan listed %q in namespace %q, want only %q", resource, action.GetNamespace(), namespace)
		}
		listed = true
	}
	if !listed {
		return fmt.Errorf("xscan never listed %q", resource)
	}
	return nil
}

func (f *fakeCluster) contextShouldBe(want string) error {
	if !f.clientCalled {
		return fmt.Errorf("xscan never built a cluster client")
	}
	if f.usedContext != want {
		return fmt.Errorf("kube context = %q, want %q", f.usedContext, want)
	}
	return nil
}
