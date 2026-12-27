package main

import (
	"context"
	"strings"
	"testing"

	"github.com/openchack/xscan/internal/engine"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

const bucketRule = `
title: t
severity: low
resourceSelectors:
  - { apiGroup: s3.aws.upbound.io, version: v1beta1, kind: Bucket }
check: { path: spec.forProvider.acl, operator: equals, value: public-read }
`

// TestRulePlannerReportsCustomRulesForMissingKinds proves a custom rule
// whose kind the cluster doesn't serve (most often a typo in apiGroup or
// kind) is reported, while a built-in rule for a missing kind isn't: most
// clusters lack most providers' CRDs, and that's not a problem.
func TestRulePlannerReportsCustomRulesForMissingKinds(t *testing.T) {
	builtin := []*engine.Rule{ruleFor("aws/s3/Bucket/builtin", bucketGK), ruleFor("kubernetes/Pod/builtin", podGK)}
	store := NewRuleStore(builtin)
	store.Set(types.NamespacedName{Namespace: "xscan", Name: "acme"}, map[string]string{
		"acme.Bucket.x.yaml": bucketRule,
		"acme.Pod.y.yaml":    minimalRule,
	})

	status := &RuleStatus{}
	p := &rulePlanner{
		Store:   store,
		Watcher: newFakeWatchTarget().watcher(),
		Status:  status,
		Builtin: builtin,
		Log:     log.Log,
	}
	p.Refresh(context.Background())

	active, problems := status.Get()
	if active != 4 {
		t.Errorf("active = %d, want 4", active)
	}
	if len(problems) != 1 || problems[0].RuleID != "acme/Bucket/x" || !strings.Contains(problems[0].Error, "not served") {
		t.Fatalf("problems = %+v, want one not-served problem for acme/Bucket/x", problems)
	}
	if problems[0].ConfigMap != "xscan/acme" || problems[0].Key != "acme.Bucket.x.yaml" {
		t.Errorf("problem = %+v, want it to name ConfigMap xscan/acme key acme.Bucket.x.yaml", problems[0])
	}
}
