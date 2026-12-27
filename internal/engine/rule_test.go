package engine

import (
	"strings"
	"testing"

	xscan "github.com/openchack/xscan"
)

// TestDefaultRulesLoad guards the go:embed wiring in embed.go: it's easy for
// a rename or a broken embed pattern to silently ship a binary with an empty
// or wrong rule set, since embed.go's xscan.DefaultRules() was previously only
// ever exercised by manually running the built container image.
func TestDefaultRulesLoad(t *testing.T) {
	rules, err := LoadRules(xscan.DefaultRules())
	if err != nil {
		t.Fatalf("LoadRules(xscan.DefaultRules()): %v", err)
	}

	want := []string{
		"kubernetes/Pod/no-latest-tag",
		"kubernetes/Pod/no-privileged-container",
		"aws/s3/Bucket/no-public-acl",
		"aws/ec2/SecurityGroupIngressRule/no-public-ingress",
		"gcp/compute/Firewall/no-public-ingress",
		"azure/storage/Account/no-public-blob-access",
		"azure/containerservice/KubernetesCluster/cni-networking-required",
		"helm/Release/pinned-chart-version",
		"kubernetes/Pod/run-as-non-root",
		"kubernetes/Pod/no-privilege-escalation",
		"kubernetes/Pod/no-host-network",
		"kubernetes/Pod/no-host-pid",
		"kubernetes/Pod/no-host-ipc",
		"kubernetes/Pod/no-host-path-volume",
		"kubernetes/Pod/no-automount-service-account-token",
		"kubernetes/Pod/seccomp-profile-required",
		"kubernetes/Pod/no-dangerous-capabilities-added",
		"kubernetes/Pod/no-default-namespace",
		"kubernetes/Service/loadbalancer-source-ranges-required",
		"kubernetes/Ingress/tls-required",
		"kubernetes/ServiceAccount/no-automount-token",
		"kubernetes/ClusterRole/no-wildcard-resources",
		"kubernetes/ClusterRole/no-wildcard-verbs",
		"kubernetes/ClusterRoleBinding/no-cluster-admin-binding",
		"helm/Release/no-kube-system-namespace",
		"aws/rds/Instance/encryption-at-rest-required",
		"aws/rds/Instance/no-public-access",
		"aws/ec2/EBSVolume/encryption-required",
		"aws/kms/Key/key-rotation-required",
		"aws/ec2/SecurityGroupIngressRule/no-public-ssh-ingress",
		"aws/ec2/SecurityGroupIngressRule/no-public-rdp-ingress",
		"aws/iam/Policy/no-wildcard-action",
		"aws/eks/Cluster/no-public-endpoint",
		"aws/sqs/Queue/encryption-required",
		"aws/sns/Topic/encryption-required",
		"azure/storage/Account/https-traffic-only-required",
		"azure/storage/Account/min-tls-version",
		"azure/containerservice/KubernetesCluster/rbac-required",
		"azure/containerservice/KubernetesCluster/private-cluster-required",
		"azure/keyvault/Vault/purge-protection-required",
		"gcp/storage/Bucket/uniform-bucket-level-access-required",
		"gcp/sql/DatabaseInstance/no-public-ip",
		"gcp/container/Cluster/private-cluster-required",
		"gcp/compute/Instance/no-public-ip",
		"vault/Mount/seal-wrap-required",
		"vault/Mount/no-audit-log-exclusion",
		"aws/ProviderConfig/no-static-credentials",
		"azure/ProviderConfig/no-static-credentials",
		"gcp/ProviderConfig/no-static-credentials",
		"kubernetes/no-embedded-secret",
		"kubernetes/Service/selector-must-match-a-pod",
		"kubernetes/Pod/service-account-must-exist",
		"kubernetes/Ingress/backend-service-must-exist",
	}

	got := make(map[string]*Rule, len(rules))
	for _, r := range rules {
		got[r.ID] = r
	}

	if len(got) != len(want) {
		t.Errorf("loaded %d rules, want %d: %v", len(got), len(want), got)
	}

	for _, id := range want {
		rule, ok := got[id]
		if !ok {
			t.Errorf("expected embedded rule %q, not found", id)
			continue
		}
		if rule.Title == "" {
			t.Errorf("rule %q has no title", id)
		}
		if !IsKnownSeverity(rule.Severity) {
			t.Errorf("rule %q has unknown severity %q", id, rule.Severity)
		}
		if len(rule.ResourceSelectors) == 0 {
			t.Errorf("rule %q has no resourceSelectors", id)
		}
	}
}

func TestLoadRuleFSMissingFile(t *testing.T) {
	_, err := LoadRuleFS(xscan.DefaultRules(), "does/not/exist")
	if err == nil {
		t.Error("expected an error loading a nonexistent rule, got nil")
	}
}

func TestRuleDocsURL(t *testing.T) {
	if got := RuleDocsURL("aws/s3/Bucket/no-public-acl"); got != "https://xscan.openchack.com/reference/rules/aws/s3/bucket/no-public-acl/" {
		t.Errorf("RuleDocsURL = %q", got)
	}
}

func TestMergeRules(t *testing.T) {
	builtIn := []*Rule{{ID: "kubernetes/Pod/a"}, {ID: "kubernetes/Pod/b"}}
	custom := []*Rule{{ID: "acme/Pod/c"}}

	merged, err := MergeRules(builtIn, custom)
	if err != nil {
		t.Fatalf("MergeRules: %v", err)
	}
	var ids []string
	for _, r := range merged {
		ids = append(ids, r.ID)
	}
	if got, want := strings.Join(ids, ","), "kubernetes/Pod/a,kubernetes/Pod/b,acme/Pod/c"; got != want {
		t.Errorf("merged IDs = %s, want %s", got, want)
	}

	// A custom rule may not silently replace a built-in one: a scanner that
	// lets a rule file shadow a check by reusing its ID is easy to weaken.
	_, err = MergeRules(builtIn, []*Rule{{ID: "kubernetes/Pod/b"}})
	if err == nil || !strings.Contains(err.Error(), `"kubernetes/Pod/b"`) {
		t.Errorf("duplicate ID: err = %v, want an error naming the rule", err)
	}

	if merged, err := MergeRules(); err != nil || len(merged) != 0 {
		t.Errorf("MergeRules() = %v, %v; want empty, nil", merged, err)
	}
}

// TestUpboundRulesCoverBothScopes checks every built-in rule on an Upbound
// provider's managed resource selects both API groups the provider serves
// it in: cluster-scoped (s3.aws.upbound.io) and namespaced
// (s3.aws.m.upbound.io). Crossplane v2 providers serve both, and missing
// one means a scan of it passes silently.
func TestUpboundRulesCoverBothScopes(t *testing.T) {
	rules, err := LoadRules(xscan.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rules {
		type target struct{ group, kind, checkPath string }
		have := map[target]bool{}
		for _, sel := range r.ResourceSelectors {
			have[target{sel.ApiGroup, sel.Kind, sel.CheckPath}] = true
		}
		for tg := range have {
			// ClusterProviderConfig is new in v2 and only served in the .m. group.
			if !strings.HasSuffix(tg.group, ".upbound.io") || tg.kind == "ClusterProviderConfig" {
				continue
			}
			other := strings.TrimSuffix(tg.group, ".upbound.io") + ".m.upbound.io"
			if strings.HasSuffix(tg.group, ".m.upbound.io") {
				other = strings.TrimSuffix(tg.group, ".m.upbound.io") + ".upbound.io"
			}
			if !have[target{other, tg.kind, tg.checkPath}] {
				t.Errorf("%s selects %s in %s but not in %s", r.ID, tg.kind, tg.group, other)
			}
		}
	}
}
