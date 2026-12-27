package engine

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v5"
	"gopkg.in/yaml.v3"

	xscan "github.com/openchack/xscan"
)

// TestRulesMatchSchema validates every embedded rule file's raw YAML
// structure against schemas/rule.schema.json. It parses into a generic
// map (not the typed Rule struct) deliberately: unmarshaling into Rule
// would silently ignore unknown/misspelled fields, defeating the schema's
// additionalProperties:false checks — this is what actually catches typos
// like "servrity" that Go's struct decoding would just drop.
func TestRulesMatchSchema(t *testing.T) {
	schema, err := jsonschema.Compile("../../schemas/rule.schema.json")
	if err != nil {
		t.Fatalf("compiling schema: %v", err)
	}

	err = fs.WalkDir(xscan.DefaultRules(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return nil
		}

		data, err := fs.ReadFile(xscan.DefaultRules(), path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}

		var doc interface{}
		if err := yaml.Unmarshal(data, &doc); err != nil {
			t.Fatalf("parsing %s: %v", path, err)
		}

		if err := schema.Validate(doc); err != nil {
			t.Errorf("%s does not match schemas/rule.schema.json:\n%v", path, err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking rules: %v", err)
	}
}

// TestSchemaRejectsInvalidRules guards against a vacuously permissive
// schema (e.g. a typo'd $ref that silently matches everything) by
// confirming it actually rejects known-bad documents, not just accepts
// known-good ones.
func TestSchemaRejectsInvalidRules(t *testing.T) {
	schema, err := jsonschema.Compile("../../schemas/rule.schema.json")
	if err != nil {
		t.Fatalf("compiling schema: %v", err)
	}

	valid := `
title: x
severity: high
resourceSelectors:
  - apiGroup: ""
    version: v1
    kind: Pod
check:
  path: a
  operator: exists
`

	tests := []struct {
		name string
		yaml string
	}{
		{"missing severity", `
title: x
resourceSelectors:
  - apiGroup: ""
    version: v1
    kind: Pod
check: {path: a, operator: exists}
`},
		{"unknown operator", `
title: x
severity: high
resourceSelectors:
  - {apiGroup: "", version: v1, kind: Pod}
check: {path: a, operator: bogus}
`},
		{"unknown severity value", `
title: x
severity: urgent
resourceSelectors:
  - {apiGroup: "", version: v1, kind: Pod}
check: {path: a, operator: exists}
`},
		{"unknown top-level field (typo)", `
title: x
severity: high
resourceSelectors:
  - {apiGroup: "", version: v1, kind: Pod}
check: {path: a, operator: exists}
servrity: high
`},
		{"empty resourceSelectors", `
title: x
severity: high
resourceSelectors: []
check: {path: a, operator: exists}
`},
	}

	// Sanity-check the "valid" fixture itself passes, so a failure in the
	// invalid cases below can't be blamed on a broken baseline.
	var validDoc interface{}
	if err := yaml.Unmarshal([]byte(valid), &validDoc); err != nil {
		t.Fatalf("parsing valid fixture: %v", err)
	}
	if err := schema.Validate(validDoc); err != nil {
		t.Fatalf("valid fixture was rejected: %v", err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc interface{}
			if err := yaml.Unmarshal([]byte(tt.yaml), &doc); err != nil {
				t.Fatalf("parsing test yaml: %v", err)
			}
			if err := schema.Validate(doc); err == nil {
				t.Errorf("expected schema to reject %q, but it was accepted", tt.name)
			}
		})
	}
}
