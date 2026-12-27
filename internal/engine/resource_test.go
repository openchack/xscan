package engine

import "testing"

func TestResourceNamespaceName(t *testing.T) {
	tests := []struct {
		name          string
		resource      Resource
		wantNamespace string
		wantName      string
	}{
		{
			name: "namespace and name present",
			resource: Resource{
				"metadata": map[string]interface{}{
					"namespace": "ns-a",
					"name":      "pod1",
				},
			},
			wantNamespace: "ns-a",
			wantName:      "pod1",
		},
		{
			name:          "neither present",
			resource:      Resource{},
			wantNamespace: "",
			wantName:      "",
		},
		{
			name: "cluster-scoped kind has no namespace key at all",
			resource: Resource{
				"metadata": map[string]interface{}{
					"name": "cluster-role-1",
				},
			},
			wantNamespace: "",
			wantName:      "cluster-role-1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			namespace, name := ResourceNamespaceName(tt.resource)
			if namespace != tt.wantNamespace || name != tt.wantName {
				t.Errorf("ResourceNamespaceName(%+v) = (%q, %q), want (%q, %q)", tt.resource, namespace, name, tt.wantNamespace, tt.wantName)
			}
		})
	}
}

func TestResourceRefOf(t *testing.T) {
	res := Resource{
		"apiVersion": "v1",
		"kind":       "Pod",
		"metadata":   map[string]interface{}{"name": "web", "namespace": "shop"},
	}
	got := ResourceRefOf(res)
	want := ResourceRef{APIVersion: "v1", Kind: "Pod", Namespace: "shop", Name: "web"}
	if got != want {
		t.Errorf("ResourceRefOf = %+v, want %+v", got, want)
	}
	if s := got.String(); s != "Pod shop/web" {
		t.Errorf("String() = %q, want %q", s, "Pod shop/web")
	}
	clusterScoped := ResourceRef{Kind: "Bucket", Name: "assets"}
	if s := clusterScoped.String(); s != "Bucket assets" {
		t.Errorf("cluster-scoped String() = %q, want %q", s, "Bucket assets")
	}
}

func TestParseResourcesWithLines(t *testing.T) {
	data := []byte(`# a comment
apiVersion: v1
kind: ConfigMap
metadata:
  name: a
---
---
# only a comment
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: b
`)
	resources, lines, err := ParseResourcesWithLines(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(resources) != 2 || len(lines) != 2 {
		t.Fatalf("got %d resources and %d lines, want 2 and 2", len(resources), len(lines))
	}
	if lines[0] != 2 || lines[1] != 10 {
		t.Errorf("lines = %v, want [2 10]", lines)
	}
}
