package engine

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/openchack/xscan/internal/fieldpath"
	"gopkg.in/yaml.v3"
)

// Resource is a parsed Kubernetes/Crossplane object. Defined as an alias
// (not a distinct type) so it interchanges freely with map[string]interface{}
// values produced while walking a resource in internal/fieldpath and operator.go.
type Resource = map[string]interface{}

// ResourceNamespaceName returns resource's metadata.namespace and
// metadata.name (either may be "" if absent — e.g. a cluster-scoped kind
// has no namespace).
func ResourceNamespaceName(resource Resource) (namespace, name string) {
	if vals := fieldpath.Resolve(resource, "metadata.namespace"); len(vals) > 0 {
		namespace, _ = vals[0].(string)
	}
	if vals := fieldpath.Resolve(resource, "metadata.name"); len(vals) > 0 {
		name, _ = vals[0].(string)
	}
	return namespace, name
}

func ParseResource(data []byte) (Resource, error) {
	var res Resource
	if err := yaml.Unmarshal(data, &res); err != nil {
		return nil, fmt.Errorf("parse resource: %w", err)
	}
	return res, nil
}

// ParseResources parses a multi-document YAML file (documents separated by
// "---"), skipping empty documents. This is what manifest files scanned from
// disk go through, since a single file commonly holds several objects.
func ParseResources(data []byte) ([]Resource, error) {
	resources, _, err := ParseResourcesWithLines(data)
	return resources, err
}

// ParseResourcesWithLines is ParseResources that also returns, for each
// resource, the 1-based line its YAML document starts on.
func ParseResourcesWithLines(data []byte) ([]Resource, []int, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))

	var resources []Resource
	var lines []int
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, nil, fmt.Errorf("parse resource: %w", err)
		}
		var res Resource
		if err := doc.Decode(&res); err != nil {
			return nil, nil, fmt.Errorf("parse resource: %w", err)
		}
		if res == nil {
			continue
		}
		line := doc.Line
		if len(doc.Content) > 0 {
			line = doc.Content[0].Line
		}
		resources = append(resources, res)
		lines = append(lines, line)
	}
	return resources, lines, nil
}

// ResourceRef identifies the object a violation is about.
type ResourceRef struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace,omitempty"`
	Name       string `json:"name"`
}

// ResourceRefOf returns resource's apiVersion, kind, namespace and name.
func ResourceRefOf(resource Resource) ResourceRef {
	namespace, name := ResourceNamespaceName(resource)
	apiVersion, _ := resource["apiVersion"].(string)
	kind, _ := resource["kind"].(string)
	return ResourceRef{APIVersion: apiVersion, Kind: kind, Namespace: namespace, Name: name}
}

// String is how a resource is shown to people: "Pod shop/web", or
// "Bucket assets" for a cluster-scoped kind.
func (r ResourceRef) String() string {
	if r.Namespace == "" {
		return r.Kind + " " + r.Name
	}
	return r.Kind + " " + r.Namespace + "/" + r.Name
}
