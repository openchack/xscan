package main

import (
	"fmt"
	"testing"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/types"
)

func TestRuleIDFromConfigMapKey(t *testing.T) {
	tests := []struct {
		key     string
		want    string
		wantErr bool
	}{
		{key: "acme.Pod.require-team-label.yaml", want: "acme/Pod/require-team-label"},
		{key: "acme.aws.s3.Bucket.no-public.yaml", want: "acme/aws/s3/Bucket/no-public"},
		{key: "no-foo.yaml", want: "no-foo"},
		{key: "acme_rules.Pod.x_y.yaml", want: "acme_rules/Pod/x_y"},
		{key: "README", wantErr: true},
		{key: "acme.Pod.no-foo.yml", wantErr: true},
		{key: ".yaml", wantErr: true},
		{key: "acme..no-foo.yaml", wantErr: true},
		{key: ".acme.no-foo.yaml", wantErr: true},
		{key: "acme.no-foo..yaml", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			got, err := ruleIDFromConfigMapKey(tt.key)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ruleIDFromConfigMapKey(%q) error = %v, wantErr %v", tt.key, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ruleIDFromConfigMapKey(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

const minimalRule = `
title: t
severity: low
resourceSelectors:
  - { apiGroup: "", version: v1, kind: Pod }
check: { path: metadata.labels.team, operator: notExists }
`

func TestRuleStoreSetReportsChangesOnly(t *testing.T) {
	s := NewRuleStore(nil)
	cm := types.NamespacedName{Namespace: "xscan", Name: "r"}
	data := map[string]string{"acme.Pod.a.yaml": minimalRule}

	if !s.Set(cm, data) {
		t.Error("first Set should report a change")
	}
	if s.Set(cm, map[string]string{"acme.Pod.a.yaml": minimalRule}) {
		t.Error("Set with identical data should not report a change")
	}
	if !s.Set(cm, map[string]string{"acme.Pod.b.yaml": minimalRule}) {
		t.Error("Set with different data should report a change")
	}
	if !s.Set(cm, nil) {
		t.Error("removing a ConfigMap should report a change")
	}
	if s.Set(cm, nil) {
		t.Error("removing an absent ConfigMap should not report a change")
	}
}

// TestRuleStoreEffectiveIsDeterministic proves the merged order doesn't
// depend on map iteration: built-ins first, then ConfigMaps by
// namespace/name, then keys in sorted order. Order decides which duplicate
// wins, so it must be stable.
func TestRuleStoreEffectiveIsDeterministic(t *testing.T) {
	builtin := []*engine.Rule{{ID: "kubernetes/Pod/x"}}
	s := NewRuleStore(builtin)
	s.Set(types.NamespacedName{Namespace: "xscan", Name: "b"}, map[string]string{"b.Pod.z.yaml": minimalRule, "b.Pod.a.yaml": minimalRule})
	s.Set(types.NamespacedName{Namespace: "xscan", Name: "a"}, map[string]string{"a.Pod.y.yaml": minimalRule})

	for range 20 {
		rules, problems := s.Effective()
		if len(problems) != 0 {
			t.Fatalf("unexpected problems: %+v", problems)
		}
		var ids []string
		for _, r := range rules {
			ids = append(ids, r.ID)
		}
		want := "[kubernetes/Pod/x a/Pod/y b/Pod/a b/Pod/z]"
		if got := fmt.Sprint(ids); got != want {
			t.Fatalf("Effective() order = %s, want %s", got, want)
		}
	}
}
