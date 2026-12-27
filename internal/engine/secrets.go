package engine

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The looksLikeSecret operator: it walks every string field under the
// check's path and reports the ones holding what looks like a literal
// credential. Two signals, from the common secret scanners:
//
//   - a value shaped like a known credential (an AWS access key ID, a
//     private key, a password in a URL, ...), whatever field it's in;
//   - a long, high-entropy value under a name that says it's secret
//     (password, token, apiKey, ...), including an env var's name.
//
// Values that only point at a secret (a path, a ${VAR} placeholder, a
// secretKeyRef) aren't secrets, and neither is what's under status (set by
// the controller, not written by people), managedFields or the
// last-applied-configuration annotation (a copy of the rest).
const operatorLooksLikeSecret = "looksLikeSecret"

// secretFinding is one field that looks like it holds a secret.
type secretFinding struct {
	path   string // e.g. data.AWS_ACCESS_KEY_ID or spec.containers[0].env[1]
	reason string // e.g. "an AWS access key ID"
}

var secretPatterns = []struct {
	re     *regexp.Regexp
	reason string
}{
	{regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`), "an AWS access key ID"},
	{regexp.MustCompile(`-----BEGIN (?:[A-Z]+ )?PRIVATE KEY-----`), "a private key"},
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}\b|\bgithub_pat_[A-Za-z0-9_]{60,}\b`), "a GitHub token"},
	{regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`), "a Slack token"},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`), "a Google API key"},
	{regexp.MustCompile(`\b[rs]k_live_[0-9A-Za-z]{20,}\b`), "a Stripe secret key"},
	{regexp.MustCompile(`\b[a-z][a-z0-9+.-]*://[^\s/:@]+:[^\s/@]+@`), "a password in a URL"},
}

// secretName matches field and env var names that say their value is
// secret. Deliberately narrow: "key" and "auth" alone name too many
// ordinary settings.
var secretName = regexp.MustCompile(`(?i)pass(word|wd|phrase)|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|credential`)

// notASecretName are names that match secretName but hold a pointer to the
// secret, or a setting about it, rather than the secret.
var notASecretName = regexp.MustCompile(`(?i)(ref|refs|selector|name|names|path|file|dir|url|uri|endpoint|type|mode|source|ttl|expir\w*|enabled|length|version|policy|rotation\w*|count)$`)

// placeholder matches values that stand for a secret supplied elsewhere.
var placeholder = regexp.MustCompile(`^\$\{[^}]+\}$|^\$\([^)]+\)$|^\{\{.*\}\}$|^<[^>]+>$`)

const (
	minSecretLength  = 12
	minSecretEntropy = 3.0 // bits per character
)

// findSecrets returns the fields under root that look like secrets, sorted
// by path. root is the resource itself when prefix is "".
func findSecrets(root interface{}, prefix string) []secretFinding {
	var out []secretFinding
	walkSecrets(root, prefix, "", prefix == "", &out)
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out
}

func walkSecrets(v interface{}, path, name string, atRoot bool, out *[]secretFinding) {
	switch val := v.(type) {
	case map[string]interface{}:
		// An env var or similar {name, value} pair: the value's name is
		// its sibling's.
		if n, ok := val["name"].(string); ok {
			if s, ok := val["value"].(string); ok {
				if reason := secretReason(n, s); reason != "" {
					*out = append(*out, secretFinding{path: path + " (" + n + ")", reason: reason})
				}
			}
		}
		for key, child := range val {
			if atRoot && key == "status" {
				continue
			}
			if key == "managedFields" || key == "kubectl.kubernetes.io/last-applied-configuration" {
				continue
			}
			if _, isPair := val["name"].(string); isPair && key == "value" {
				continue // handled above, with its name
			}
			walkSecrets(child, joinPath(path, key), key, false, out)
		}
	case []interface{}:
		for i, child := range val {
			walkSecrets(child, path+"["+strconv.Itoa(i)+"]", name, false, out)
		}
	case string:
		if reason := secretReason(name, val); reason != "" {
			*out = append(*out, secretFinding{path: path, reason: reason})
		}
	}
}

var plainKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func joinPath(path, key string) string {
	if !plainKey.MatchString(key) {
		key = strconv.Quote(key)
	}
	if path == "" {
		return key
	}
	return path + "." + key
}

// secretReason says why value, in a field called name, looks like a
// secret, or "" if it doesn't.
func secretReason(name, value string) string {
	for _, p := range secretPatterns {
		if p.re.MatchString(value) {
			return p.reason
		}
	}
	if !secretName.MatchString(name) || notASecretName.MatchString(name) {
		return ""
	}
	v := strings.TrimSpace(value)
	if len(v) < minSecretLength || strings.ContainsAny(v, " \t\n") || placeholder.MatchString(v) ||
		strings.HasPrefix(v, "/") || strings.HasPrefix(v, "./") || strings.Contains(v, "://") {
		return ""
	}
	if shannonEntropy(v) < minSecretEntropy {
		return ""
	}
	return "a high-entropy value in a field named " + strconv.Quote(name)
}

// shannonEntropy is s's entropy in bits per character.
func shannonEntropy(s string) float64 {
	counts := map[rune]int{}
	n := 0
	for _, r := range s {
		counts[r]++
		n++
	}
	var h float64
	for _, c := range counts {
		p := float64(c) / float64(n)
		h -= p * math.Log2(p)
	}
	return h
}
