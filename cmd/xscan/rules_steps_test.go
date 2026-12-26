package main

import (
	"encoding/json"
	"fmt"

	"github.com/cucumber/godog"
)

func registerRulesSteps(ctx *godog.ScenarioContext, s *scenarioState) {
	ctx.Then(`^the rule list should include "([^"]*)"$`, s.ruleListShouldInclude)
	ctx.Then(`^the rule list should not include "([^"]*)"$`, s.ruleListShouldNotInclude)
	ctx.Then(`^the explained rule should be "([^"]*)" with docs "([^"]*)"$`, s.explainedRuleShouldBe)
}

func (s *scenarioState) ruleList() (map[string]bool, error) {
	var out listRulesOutput
	if err := json.Unmarshal(s.stdout.Bytes(), &out); err != nil {
		return nil, fmt.Errorf("decoding rule list: %w\n%s", err, s.stdout.String())
	}
	if out.Count != len(out.Rules) {
		return nil, fmt.Errorf("count = %d, but %d rules listed", out.Count, len(out.Rules))
	}
	ids := map[string]bool{}
	for _, r := range out.Rules {
		ids[r.ID] = true
	}
	return ids, nil
}

func (s *scenarioState) ruleListShouldInclude(id string) error {
	ids, err := s.ruleList()
	if err != nil {
		return err
	}
	if !ids[id] {
		return fmt.Errorf("rule list doesn't include %q: %s", id, s.stdout.String())
	}
	return nil
}

func (s *scenarioState) ruleListShouldNotInclude(id string) error {
	ids, err := s.ruleList()
	if err != nil {
		return err
	}
	if ids[id] {
		return fmt.Errorf("rule list includes %q", id)
	}
	return nil
}

func (s *scenarioState) explainedRuleShouldBe(id, docsURL string) error {
	var out explainRuleOutput
	if err := json.Unmarshal(s.stdout.Bytes(), &out); err != nil {
		return fmt.Errorf("decoding explained rule: %w\n%s", err, s.stdout.String())
	}
	if out.ID != id || out.DocsURL != docsURL {
		return fmt.Errorf("explained rule %q with docs %q, want %q with docs %q", out.ID, out.DocsURL, id, docsURL)
	}
	return nil
}
