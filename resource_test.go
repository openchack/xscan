package xscan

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
