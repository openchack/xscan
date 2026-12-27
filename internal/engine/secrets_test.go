package engine

import (
	"strings"
	"testing"
)

// The credential-shaped values below are assembled at runtime from
// harmless pieces, so this file holds nothing a secret scanner would flag.
func TestSecretReason(t *testing.T) {
	rep := strings.Repeat
	tests := []struct {
		name, field, value string
		want               string // "" for not a secret
	}{
		{"AWS access key ID", "anything", "AKIA" + rep("Q", 16), "an AWS access key ID"},
		{"AWS temporary key ID", "id", "ASIA" + rep("7", 16), "an AWS access key ID"},
		{"private key", "tls.key", "-----BEGIN " + "RSA PRIVATE KEY-----\nMIIB...", "a private key"},
		{"GitHub token", "x", "gh" + "p_" + rep("a1", 18), "a GitHub token"},
		{"Slack token", "x", "xo" + "xb-" + rep("1", 12), "a Slack token"},
		{"Google API key", "x", "AI" + "za" + rep("b", 35), "a Google API key"},
		{"Stripe key", "x", "sk" + "_live_" + rep("c", 24), "a Stripe secret key"},
		{"URL password", "dsn", "mysql://app:" + "s3cr3tpw@db:3306/app", "a password in a URL"},
		{"high entropy under a secret name", "apiKey", "k3J9xQ2mL7vB4nZ8", `a high-entropy value in a field named "apiKey"`},
		{"env-style name", "DB_PASSWORD", "Vb7#pQ2!xL9m", `a high-entropy value in a field named "DB_PASSWORD"`},

		{"low entropy under a secret name", "password", "aaaaaaaaaaaaaaaa", ""},
		{"too short", "token", "k3J9xQ2", ""},
		{"placeholder", "token", "${API_TOKEN_VALUE}", ""},
		{"template", "token", "{{ .Values.apiToken }}", ""},
		{"path", "token", "/var/run/secrets/kubernetes.io/token", ""},
		{"a reference name", "secretName", "k3J9xQ2mL7vB4nZ8", ""},
		{"a setting about the secret", "tokenTTL", "k3J9xQ2mL7vB4nZ8", ""},
		{"high entropy under an ordinary name", "checksum", "3f2a9c4e8b1d7f6a0e5c2b9d8a7f6e5d", ""},
		{"URL without a password", "endpoint", "https://user@example.com/path", ""},
		{"sentence", "passwordHint", "use the one from the vault", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := secretReason(tc.field, tc.value); got != tc.want {
				t.Errorf("secretReason(%q, %q) = %q, want %q", tc.field, tc.value, got, tc.want)
			}
		})
	}
}

func TestFindSecretsPaths(t *testing.T) {
	key := "AKIA" + strings.Repeat("Z", 16)
	resource := map[string]interface{}{
		"metadata": map[string]interface{}{
			"name": "x",
			"annotations": map[string]interface{}{
				"kubectl.kubernetes.io/last-applied-configuration": `{"data":{"k":"` + key + `"}}`,
				"example.com/owner": key,
			},
			"managedFields": []interface{}{map[string]interface{}{"k": key}},
		},
		"spec": map[string]interface{}{
			"containers": []interface{}{
				map[string]interface{}{"env": []interface{}{
					map[string]interface{}{"name": "LOG_LEVEL", "value": "info"},
					map[string]interface{}{"name": "AWS_KEY", "value": key},
				}},
			},
		},
		"status": map[string]interface{}{"k": key},
	}
	got := findSecrets(resource, "")
	var paths []string
	for _, f := range got {
		paths = append(paths, f.path)
	}
	want := []string{
		`metadata.annotations."example.com/owner"`,
		"spec.containers[0].env[1] (AWS_KEY)",
	}
	if strings.Join(paths, "|") != strings.Join(want, "|") {
		t.Errorf("paths = %q, want %q", paths, want)
	}
}

func TestShannonEntropy(t *testing.T) {
	if h := shannonEntropy("aaaa"); h != 0 {
		t.Errorf("entropy of aaaa = %v, want 0", h)
	}
	if h := shannonEntropy("abcd"); h != 2 {
		t.Errorf("entropy of abcd = %v, want 2", h)
	}
}

func TestLooksLikeSecretIsNotAGuard(t *testing.T) {
	_, err := ParseRule("test/x/y", []byte(`title: t
severity: low
resourceSelectors:
  - apiGroup: ""
    version: v1
    kind: Pod
    when:
      - path: spec
        operator: looksLikeSecret
check:
  path: spec
  operator: exists
remediation:
  message: m
`))
	if err == nil || !strings.Contains(err.Error(), "not a guard") {
		t.Errorf("err = %v, want a not-a-guard error", err)
	}
}
