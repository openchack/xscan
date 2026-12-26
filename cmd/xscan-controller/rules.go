package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	xscan "github.com/openchack/xscan"
	"k8s.io/apimachinery/pkg/types"
)

// ruleKeySuffix ends every ConfigMap data key that holds a rule.
const ruleKeySuffix = ".yaml"

// ruleIDFromConfigMapKey maps a rules ConfigMap data key to the rule ID it
// holds. A rule ID is a slash-separated path such as
// "acme/Pod/require-team-label", but ConfigMap keys can't contain "/", so
// the key spells the same path with "." in place of "/" and adds ".yaml":
// "acme.Pod.require-team-label.yaml". That makes the mapping a plain,
// reversible rename of the rule file's path. It's unambiguous because a
// rule ID's segments never contain "." themselves, and an empty segment
// ("acme..x.yaml") is refused rather than guessed at.
func ruleIDFromConfigMapKey(key string) (string, error) {
	base, ok := strings.CutSuffix(key, ruleKeySuffix)
	if !ok {
		return "", fmt.Errorf("key %q does not end in %q; name each rule key after its rule ID with \".\" for \"/\", e.g. \"acme.Pod.require-team-label.yaml\" for acme/Pod/require-team-label", key, ruleKeySuffix)
	}
	segments := strings.Split(base, ".")
	if slices.Contains(segments, "") {
		return "", fmt.Errorf("key %q has an empty rule ID segment", key)
	}
	return strings.Join(segments, "/"), nil
}

// RuleProblem is a custom rule the controller couldn't use, and why. It's
// logged, served in /violations as ruleErrors, and counted in the
// xscan.rules.errors metric, so a broken ConfigMap is visible without
// reading the controller's logs.
type RuleProblem struct {
	// ConfigMap is the source ConfigMap as "namespace/name", if any.
	ConfigMap string `json:"configMap,omitempty"`
	// Key is the ConfigMap data key, if the problem is with one key.
	Key string `json:"key,omitempty"`
	// RuleID is the rule concerned, if the key could be mapped to one.
	RuleID string `json:"ruleId,omitempty"`
	Error  string `json:"error"`
}

// ruleSource is what one rules ConfigMap currently contributes.
type ruleSource struct {
	data     map[string]string
	rules    []*xscan.Rule
	problems []RuleProblem
}

// RuleStore holds the built-in rules plus the rules each rules ConfigMap
// contributes, keyed by the ConfigMap's NamespacedName (the same shape as
// ExceptionStore), and merges them into the rule set the controller runs.
type RuleStore struct {
	builtin []*xscan.Rule

	mu      sync.Mutex
	sources map[types.NamespacedName]ruleSource
}

// NewRuleStore returns a store whose rule set starts as builtin, which may
// be empty when the built-in rules are turned off.
func NewRuleStore(builtin []*xscan.Rule) *RuleStore {
	return &RuleStore{builtin: builtin, sources: map[types.NamespacedName]ruleSource{}}
}

// Set replaces the rules contributed by the ConfigMap name with those
// parsed from data. A nil or empty data removes the ConfigMap's rules. It
// reports whether anything changed, so a periodic resync of an unchanged
// ConfigMap doesn't trigger a rescan of the whole cluster.
func (s *RuleStore) Set(name types.NamespacedName, data map[string]string) (changed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	old, existed := s.sources[name]
	if len(data) == 0 {
		delete(s.sources, name)
		return existed
	}
	if existed && maps.Equal(old.data, data) {
		return false
	}

	rules, problems := parseRulesConfigMap(name, data)
	s.sources[name] = ruleSource{data: maps.Clone(data), rules: rules, problems: problems}
	return true
}

// parseRulesConfigMap parses every key of a rules ConfigMap, in sorted key
// order. A key that isn't a valid rule becomes a RuleProblem and doesn't
// stop the other keys from loading.
func parseRulesConfigMap(name types.NamespacedName, data map[string]string) ([]*xscan.Rule, []RuleProblem) {
	var rules []*xscan.Rule
	var problems []RuleProblem
	for _, key := range slices.Sorted(maps.Keys(data)) {
		id, err := ruleIDFromConfigMapKey(key)
		if err != nil {
			problems = append(problems, RuleProblem{ConfigMap: name.String(), Key: key, Error: err.Error()})
			continue
		}
		rule, err := xscan.ParseRule(id, []byte(data[key]))
		if err != nil {
			problems = append(problems, RuleProblem{ConfigMap: name.String(), Key: key, RuleID: id, Error: err.Error()})
			continue
		}
		rules = append(rules, rule)
	}
	return rules, problems
}

// Effective merges the built-in rules with every ConfigMap's rules, in a
// fixed order: built-ins first, then ConfigMaps sorted by namespace/name,
// each in key order. A rule whose ID is already taken by an earlier one is
// left out and reported, so a ConfigMap can't replace a built-in rule, and
// of two ConfigMaps defining the same ID the first by name wins. problems
// also includes every parse problem.
func (s *RuleStore) Effective() (rules []*xscan.Rule, problems []RuleProblem) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rules = slices.Clone(s.builtin)

	names := slices.SortedFunc(maps.Keys(s.sources), func(a, b types.NamespacedName) int {
		return strings.Compare(a.String(), b.String())
	})
	for _, name := range names {
		src := s.sources[name]
		problems = append(problems, src.problems...)
		for _, rule := range src.rules {
			merged, err := xscan.MergeRules(rules, []*xscan.Rule{rule})
			if err != nil {
				problems = append(problems, RuleProblem{
					ConfigMap: name.String(),
					Key:       strings.ReplaceAll(rule.ID, "/", ".") + ruleKeySuffix,
					RuleID:    rule.ID,
					Error:     err.Error() + "; this definition is ignored and the earlier one kept",
				})
				continue
			}
			rules = merged
		}
	}
	return rules, problems
}
