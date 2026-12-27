package discover

import (
	"errors"
	"regexp"
	"slices"
	"testing"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	pod        = schema.GroupVersionKind{Version: "v1", Kind: "Pod"}
	deployment = schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"}
	bucket     = schema.GroupVersionKind{Group: "s3.aws.upbound.io", Version: "v1beta1", Kind: "Bucket"}
)

// clusterMapper serves Pods, Deployments and Buckets, as a cluster with
// Crossplane's AWS provider would.
func clusterMapper() meta.RESTMapper {
	gvks := []schema.GroupVersionKind{pod, deployment, bucket}
	var versions []schema.GroupVersion
	for _, gvk := range gvks {
		versions = append(versions, gvk.GroupVersion())
	}
	mapper := meta.NewDefaultRESTMapper(versions)
	for _, gvk := range gvks {
		mapper.Add(gvk, meta.RESTScopeNamespace)
	}
	return mapper
}

func selects(gvks ...schema.GroupVersionKind) *engine.Rule {
	rule := &engine.Rule{}
	for _, gvk := range gvks {
		rule.ResourceSelectors = append(rule.ResourceSelectors, engine.ResourceSelector{ApiGroup: gvk.Group, Version: gvk.Version, Kind: gvk.Kind})
	}
	return rule
}

func TestTargets(t *testing.T) {
	table := schema.GroupVersionKind{Group: "dynamodb.aws.upbound.io", Version: "v1beta1", Kind: "Table"}
	graphRule := selects(deployment)
	graphRule.Check.Operator = "refersTo"
	wildcard := &engine.Rule{ResourceSelectors: []engine.ResourceSelector{{ApiGroup: "*", Kind: "*"}}}

	tests := []struct {
		name        string
		rules       []*engine.Rule
		groupRegex  *regexp.Regexp
		want        []schema.GroupVersionKind
		wantMissing []schema.GroupKind
	}{
		{name: "no rules"},
		{
			name:  "every kind the rules select, in first-seen order",
			rules: []*engine.Rule{selects(bucket, pod), selects(deployment)},
			want:  []schema.GroupVersionKind{bucket, pod, deployment},
		},
		{
			name:  "a kind two rules select, once",
			rules: []*engine.Rule{selects(pod), selects(pod, deployment)},
			want:  []schema.GroupVersionKind{pod, deployment},
		},
		{
			name:  "the served version, not the rule's",
			rules: []*engine.Rule{selects(schema.GroupVersionKind{Group: "apps", Version: "*", Kind: "Deployment"})},
			want:  []schema.GroupVersionKind{deployment},
		},
		{
			name:        "a kind the cluster doesn't serve is missing",
			rules:       []*engine.Rule{selects(table, pod)},
			want:        []schema.GroupVersionKind{pod},
			wantMissing: []schema.GroupKind{table.GroupKind()},
		},
		{
			name:  "graph rules are skipped",
			rules: []*engine.Rule{graphRule, selects(pod)},
			want:  []schema.GroupVersionKind{pod},
		},
		{
			name:  "wildcard selectors are skipped",
			rules: []*engine.Rule{wildcard, selects(pod)},
			want:  []schema.GroupVersionKind{pod},
		},
		{
			name:       "apiGroup regex narrows the kinds",
			rules:      []*engine.Rule{selects(pod, deployment, bucket, table)},
			groupRegex: regexp.MustCompile(`^s3\.aws\.upbound\.io$`),
			// table is filtered out before it's looked up, so it isn't missing.
			want: []schema.GroupVersionKind{bucket},
		},
		{
			name:       "apiGroup regex for the core group",
			rules:      []*engine.Rule{selects(pod, deployment)},
			groupRegex: regexp.MustCompile(`^$`),
			want:       []schema.GroupVersionKind{pod},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mappings, missing := Targets(clusterMapper(), tt.rules, tt.groupRegex)

			var got []schema.GroupVersionKind
			for _, m := range mappings {
				got = append(got, m.GroupVersionKind)
				if m.Scope.Name() != meta.RESTScopeNameNamespace {
					t.Errorf("%v scope = %v, want the mapper's", m.GroupVersionKind, m.Scope.Name())
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("mappings = %v, want %v", got, tt.want)
			}

			var gotMissing []schema.GroupKind
			for _, m := range missing {
				gotMissing = append(gotMissing, m.GroupKind)
				if !meta.IsNoMatchError(m.Err) {
					t.Errorf("missing %v: Err = %v, want a no-match error", m.GroupKind, m.Err)
				}
			}
			if !slices.Equal(gotMissing, tt.wantMissing) {
				t.Errorf("missing = %v, want %v", gotMissing, tt.wantMissing)
			}
		})
	}
}

// failingMapper fails every lookup, as when discovery can't reach the
// API server.
type failingMapper struct {
	meta.RESTMapper
	err error
}

func (f failingMapper) RESTMapping(schema.GroupKind, ...string) (*meta.RESTMapping, error) {
	return nil, f.err
}

// TestTargetsKeepsTheMapperError: Targets reports every failed lookup with
// the mapper's own error, so callers can tell "not installed" (a no-match
// error) from a failure that should stop them.
func TestTargetsKeepsTheMapperError(t *testing.T) {
	unreachable := errors.New("the server is unreachable")
	mappings, missing := Targets(failingMapper{err: unreachable}, []*engine.Rule{selects(pod, deployment)}, nil)
	if len(mappings) != 0 {
		t.Errorf("mappings = %v, want none", mappings)
	}
	if len(missing) != 2 {
		t.Fatalf("missing = %v, want Pod and Deployment", missing)
	}
	for _, m := range missing {
		if !errors.Is(m.Err, unreachable) {
			t.Errorf("missing %v: Err = %v, want the mapper's error", m.GroupKind, m.Err)
		}
	}
}
