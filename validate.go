package xscan

import (
	"bytes"
	_ "embed"
	"fmt"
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
// an error instead of being silently dropped. Use it for rules that come
// from somewhere less trusted than the built-in set, such as ConfigMaps.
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
	return &rule, nil
}
