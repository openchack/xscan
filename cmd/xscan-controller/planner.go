package main

import (
	"context"
	"errors"
	"sync"

	"github.com/go-logr/logr"
	"github.com/openchack/xscan/internal/engine"
)

// rulePlanner turns the RuleStore into the running rule set: Refresh runs
// once at startup and again on every rules ConfigMap change.
type rulePlanner struct {
	Store   *RuleStore
	Watcher *Watcher
	Status  *RuleStatus
	Builtin []*engine.Rule
	Log     logr.Logger

	mu sync.Mutex
}

// Refresh merges the rules, applies them to the Watcher (new watches and a
// rescan), and records the outcome in Status. Every problem is logged; none
// of them stops the other rules from running.
func (p *rulePlanner) Refresh(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()

	rules, problems := p.Store.Effective()
	watchProblems, missing := p.Watcher.Apply(ctx, rules)

	builtin := make(map[string]bool, len(p.Builtin))
	for _, r := range p.Builtin {
		builtin[r.ID] = true
	}
	var custom []*engine.Rule
	for _, r := range rules {
		if !builtin[r.ID] {
			custom = append(custom, r)
		}
	}
	for _, m := range missing {
		// Only custom rules: most clusters don't serve most built-in
		// rules' kinds, but a custom rule for a kind that isn't served is
		// most likely a typo in its apiGroup or kind.
		watchProblems = append(watchProblems, kindProblems(custom, m.GroupKind,
			"kind "+m.GroupKind.String()+" is not served by this cluster (is its CRD installed, and are apiGroup and kind spelled right?)")...)
	}
	for i := range watchProblems {
		if watchProblems[i].ConfigMap == "" {
			watchProblems[i].ConfigMap, watchProblems[i].Key = p.Store.Origin(watchProblems[i].RuleID)
		}
	}
	problems = append(problems, watchProblems...)

	p.Status.Set(len(rules), problems)

	for _, prob := range problems {
		p.Log.Error(errors.New(prob.Error), "custom rule problem", "configMap", prob.ConfigMap, "key", prob.Key, "ruleId", prob.RuleID)
	}
	p.Log.Info("rules active", "total", len(rules), "builtin", len(rules)-len(custom), "custom", len(custom), "problems", len(problems), "watchedKinds", len(p.Watcher.Watched()))
	if len(rules) == 0 {
		p.Log.Info("WARNING: no rules are active, so there is nothing to check; add rules ConfigMaps, or turn the built-in rules back on")
	}
}
