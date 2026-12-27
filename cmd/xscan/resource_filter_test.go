package main

import (
	"testing"

	"github.com/openchack/xscan/internal/engine"
)

func TestResourceFilterSet(t *testing.T) {
	var f resourceFilter
	if err := f.Set("Bucket, ProviderConfig.aws.upbound.io"); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("Pod"); err != nil {
		t.Fatal(err)
	}
	want := []kindRef{
		{kind: "Bucket"},
		{kind: "ProviderConfig", group: "aws.upbound.io", grouped: true},
		{kind: "Pod"},
	}
	if len(f) != len(want) {
		t.Fatalf("got %+v, want %+v", f, want)
	}
	for i := range want {
		if f[i] != want[i] {
			t.Errorf("value %d = %+v, want %+v", i, f[i], want[i])
		}
	}

	for _, bad := range []string{"", ",", ".aws.upbound.io"} {
		var f resourceFilter
		if err := f.Set(bad); err == nil {
			t.Errorf("Set(%q) = nil, want an error", bad)
		}
	}
}

func TestResourceFilterMatchesResource(t *testing.T) {
	pod := engine.Resource{"apiVersion": "v1", "kind": "Pod"}
	bucket := engine.Resource{"apiVersion": "s3.aws.upbound.io/v1beta1", "kind": "Bucket"}

	tests := []struct {
		filter resourceFilter
		res    engine.Resource
		want   bool
	}{
		{nil, pod, true},
		{resourceFilter{{kind: "pod"}}, pod, true},
		{resourceFilter{{kind: "Pod", group: "", grouped: true}}, pod, true},
		{resourceFilter{{kind: "Pod", group: "apps", grouped: true}}, pod, false},
		{resourceFilter{{kind: "Bucket", group: "s3.aws.upbound.io", grouped: true}}, bucket, true},
		{resourceFilter{{kind: "Bucket", group: "S3.aws.upbound.io", grouped: true}}, bucket, false},
		{resourceFilter{{kind: "Pod"}}, bucket, false},
	}
	for _, tt := range tests {
		if got := tt.filter.matchesResource(tt.res); got != tt.want {
			t.Errorf("%v.matchesResource(%v) = %v, want %v", tt.filter, tt.res, got, tt.want)
		}
	}
}
