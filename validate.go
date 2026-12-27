package xscan

import (
	"bytes"
	_ "embed"
	"fmt"
	"regexp"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v5"
	"gopkg.in/yaml.v3"
)

//go:embed schemas/rule.schema.json
var ruleSchemaJSON []byte

const ruleSchemaURL = "https://github.com/openchack/xscan/schemas/rule.schema.json"

var compileRuleSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	c := jsonschema.NewCompiler()
	if err := c.AddResource(ruleSchemaURL, bytes.NewReader(ruleSchemaJSON)); err != nil {
		return nil, err
	}
	return c.Compile(ruleSchemaURL)
})

// ParseRule parses one rule file's YAML and gives it the ID id. Unlike
// LoadRuleFS, it first validates the document against
// schemas/rule.schema.json, so a misspelled field or a missing check is
// an error instead of being silently dropped, and it compiles every
// matches/notMatches regex. Use it for rules that come from somewhere less
// trusted than the built-in set, such as ConfigMaps.
func ParseRule(id string, data []byte) (*Rule, error) {
	schema, err := compileRuleSchema()
	if err != nil {
		return nil, fmt.Errorf("compiling rule schema: %w", err)
	}

	var doc interface{}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse rule %q: %w", id, err)
	}
	if err := schema.Validate(doc); err != nil {
		return nil, fmt.Errorf("rule %q does not match the rule schema: %w", id, err)
	}

	var rule Rule
	if err := yaml.Unmarshal(data, &rule); err != nil {
		return nil, fmt.Errorf("parse rule %q: %w", id, err)
	}
	rule.ID = id

	if err := checkRegexes(&rule); err != nil {
		return nil, fmt.Errorf("rule %q: %w", id, err)
	}
	return &rule, nil
}

// checkRegexes compiles every matches/notMatches pattern in rule. The
// engine treats a pattern that doesn't compile as never matching, which
// would make a typo'd rule silently pass everything.
func checkRegexes(rule *Rule) error {
	for i, sel := range rule.ResourceSelectors {
		for j, cond := range sel.When {
			if cond.Operator == operatorLooksLikeSecret || IsGraphOperator(cond.Operator) {
				return fmt.Errorf("resourceSelectors[%d].when[%d]: %s is a check operator, not a guard", i, j, cond.Operator)
			}
		}
	}
	if IsGraphOperator(rule.Check.Operator) {
		if _, err := graphTargets(rule.Check.Value); err != nil {
			return fmt.Errorf("check: %s: %w", rule.Check.Operator, err)
		}
	}
	check := func(where, operator string, value interface{}) error {
		if operator != "matches" && operator != "notMatches" {
			return nil
		}
		if _, err := regexp.Compile(toString(value)); err != nil {
			return fmt.Errorf("%s: invalid regex: %w", where, err)
		}
		return nil
	}
	if err := check("check", rule.Check.Operator, rule.Check.Value); err != nil {
		return err
	}
	for i, sel := range rule.ResourceSelectors {
		for j, cond := range sel.When {
			if err := check(fmt.Sprintf("resourceSelectors[%d].when[%d]", i, j), cond.Operator, cond.Value); err != nil {
				return err
			}
		}
	}
	return nil
}
