package engine

import (
	"reflect"
	"testing"
)

func TestResolvePath(t *testing.T) {
	root := map[string]interface{}{
		"kind": "Pod",
		"spec": map[string]interface{}{
			"containers": []interface{}{
				map[string]interface{}{"name": "a", "image": "nginx:latest"},
				map[string]interface{}{"name": "b", "image": "redis:7"},
			},
		},
	}

	tests := []struct {
		name string
		root interface{}
		path string
		want []interface{}
	}{
		{
			name: "empty path returns the root itself",
			root: root,
			path: "",
			want: []interface{}{root},
		},
		{
			name: "simple field access",
			root: root,
			path: "kind",
			want: []interface{}{"Pod"},
		},
		{
			name: "wildcard expands every array element",
			root: root,
			path: "spec.containers[*].image",
			want: []interface{}{"nginx:latest", "redis:7"},
		},
		{
			name: "indexed access selects one element",
			root: root,
			path: "spec.containers[0].name",
			want: []interface{}{"a"},
		},
		{
			name: "out-of-bounds index yields nothing",
			root: root,
			path: "spec.containers[5].name",
			want: nil,
		},
		{
			name: "wildcard on an object yields the object",
			root: map[string]interface{}{"vpcConfig": map[string]interface{}{"public": true}},
			path: "vpcConfig[*].public",
			want: []interface{}{true},
		},
		{
			name: "an index on an object yields nothing",
			root: map[string]interface{}{"vpcConfig": map[string]interface{}{"public": true}},
			path: "vpcConfig[0].public",
			want: nil,
		},
		{
			name: "wildcard on a scalar yields nothing",
			root: map[string]interface{}{"tags": "a"},
			path: "tags[*]",
			want: nil,
		},
		{
			name: "missing key yields nothing",
			root: root,
			path: "spec.missing",
			want: nil,
		},
		{
			name: "indexing a non-array yields nothing",
			root: root,
			path: "kind[0]",
			want: nil,
		},
		{
			name: "non-map root yields nothing for a non-empty path",
			root: "just a string",
			path: "kind",
			want: nil,
		},
		{
			name: "malformed segment yields nothing",
			root: root,
			path: "spec.containers[bad]",
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolvePath(tt.root, tt.path)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("resolvePath(%q) = %#v, want %#v", tt.path, got, tt.want)
			}
		})
	}
}
