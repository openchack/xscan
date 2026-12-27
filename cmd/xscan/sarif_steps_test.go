package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
	"github.com/openchack/xscan/internal/engine"
	"github.com/santhosh-tekuri/jsonschema/v5"
)

// sarifState is what the SARIF steps decode from a run's stdout, or build
// from violations handed straight to the converter.
type sarifState struct {
	s          *scenarioState
	log        map[string]any
	violations []engine.Violation
}

func registerSARIFSteps(ctx *godog.ScenarioContext, s *scenarioState) {
	st := &sarifState{s: s}
	ctx.Then(`^the output should be a valid SARIF 2\.1\.0 document$`, st.validSARIF)
	ctx.Then(`^it should contain exactly (\d+) results?$`, st.resultCount)
	ctx.Then(`^result (\d+)'s ruleId should be "([^"]*)"$`, st.resultRuleID)
	ctx.Then(`^result (\d+)'s level should be "([^"]*)"$`, st.resultLevel)
	ctx.Then(`^result (\d+)'s location should reference file "([^"]*)" at line (\d+)$`, st.resultLocation)
	ctx.Then(`^result (\d+) should be suppressed with justification "([^"]*)"$`, st.resultSuppressed)
	ctx.Then(`^rule "([^"]*)" should have a help link$`, st.ruleHelpLink)
	ctx.Given(`^violations of severity ((?:"[^"]*"(?:, | and |, and )?)+)$`, st.violationsOfSeverity)
	ctx.When(`^I convert them to SARIF$`, st.convert)
	ctx.Then(`^the SARIF levels should be ((?:"[^"]*"(?:, )?)+) respectively$`, st.levelsShouldBe)
}

// sarifSchema is the official OASIS SARIF 2.1.0 schema, compiled once.
var sarifSchema = func() *jsonschema.Schema {
	data, err := os.ReadFile("testdata/sarif-schema-2.1.0.json")
	if err != nil {
		panic(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("sarif.json", bytes.NewReader(data)); err != nil {
		panic(err)
	}
	return c.MustCompile("sarif.json")
}()

func (st *sarifState) decode(data []byte) error {
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("output is not JSON: %w\n%s", err, data)
	}
	if err := sarifSchema.Validate(doc); err != nil {
		return fmt.Errorf("output is not valid SARIF 2.1.0: %w", err)
	}
	m, _ := doc.(map[string]any)
	if m["version"] != "2.1.0" {
		return fmt.Errorf("version = %v, want 2.1.0", m["version"])
	}
	runs, _ := m["runs"].([]any)
	if len(runs) != 1 {
		return fmt.Errorf("want exactly 1 run, got %d", len(runs))
	}
	st.log = m
	return nil
}

func (st *sarifState) validSARIF() error { return st.decode(st.s.stdout.Bytes()) }

func (st *sarifState) run() map[string]any {
	return st.log["runs"].([]any)[0].(map[string]any)
}

func (st *sarifState) results() ([]any, error) {
	results, ok := st.run()["results"].([]any)
	if !ok {
		return nil, fmt.Errorf("results is %T, want an array", st.run()["results"])
	}
	return results, nil
}

func (st *sarifState) result(n int) (map[string]any, error) {
	results, err := st.results()
	if err != nil {
		return nil, err
	}
	if n < 1 || n > len(results) {
		return nil, fmt.Errorf("no result %d (got %d)", n, len(results))
	}
	return results[n-1].(map[string]any), nil
}

func (st *sarifState) resultCount(want int) error {
	results, err := st.results()
	if err != nil {
		return err
	}
	if len(results) != want {
		return fmt.Errorf("got %d results, want %d", len(results), want)
	}
	return nil
}

func (st *sarifState) resultField(n int, field, want string) error {
	r, err := st.result(n)
	if err != nil {
		return err
	}
	if r[field] != want {
		return fmt.Errorf("result %d's %s = %v, want %q", n, field, r[field], want)
	}
	return nil
}

func (st *sarifState) resultRuleID(n int, want string) error {
	return st.resultField(n, "ruleId", want)
}

func (st *sarifState) resultLevel(n int, want string) error {
	return st.resultField(n, "level", want)
}

func (st *sarifState) resultLocation(n int, file string, line int) error {
	r, err := st.result(n)
	if err != nil {
		return err
	}
	locs, _ := r["locations"].([]any)
	if len(locs) == 0 {
		return fmt.Errorf("result %d has no locations", n)
	}
	phys, _ := locs[0].(map[string]any)["physicalLocation"].(map[string]any)
	uri, _ := phys["artifactLocation"].(map[string]any)["uri"].(string)
	if uri != file && !strings.HasSuffix(uri, "/"+file) {
		return fmt.Errorf("location uri = %q, want %q", uri, file)
	}
	region, _ := phys["region"].(map[string]any)
	if got, _ := region["startLine"].(float64); int(got) != line {
		return fmt.Errorf("startLine = %v, want %d", region["startLine"], line)
	}
	return nil
}

func (st *sarifState) resultSuppressed(n int, justification string) error {
	r, err := st.result(n)
	if err != nil {
		return err
	}
	sups, _ := r["suppressions"].([]any)
	if len(sups) != 1 {
		return fmt.Errorf("result %d has %d suppressions, want 1", n, len(sups))
	}
	sup := sups[0].(map[string]any)
	if sup["justification"] != justification || sup["status"] != "accepted" {
		return fmt.Errorf("suppression = %v, want accepted with justification %q", sup, justification)
	}
	return nil
}

func (st *sarifState) ruleHelpLink(id string) error {
	driver := st.run()["tool"].(map[string]any)["driver"].(map[string]any)
	rules, _ := driver["rules"].([]any)
	for _, r := range rules {
		rule := r.(map[string]any)
		if rule["id"] == id {
			if uri, _ := rule["helpUri"].(string); strings.HasPrefix(uri, "https://") {
				return nil
			}
			return fmt.Errorf("rule %s helpUri = %v", id, rule["helpUri"])
		}
	}
	return fmt.Errorf("rule %s not in tool.driver.rules", id)
}

// quoted returns the "..." strings in list, in order.
func quoted(list string) []string {
	parts := strings.Split(list, `"`)
	var vals []string
	for i := 1; i < len(parts); i += 2 {
		vals = append(vals, parts[i])
	}
	return vals
}

func (st *sarifState) violationsOfSeverity(list string) error {
	for i, sev := range quoted(list) {
		st.violations = append(st.violations, engine.Violation{
			RuleID:   "test/rule-" + strconv.Itoa(i),
			Severity: sev,
			Message:  "a " + sev + " finding",
		})
	}
	return nil
}

func (st *sarifState) convert() error {
	var buf bytes.Buffer
	report := engine.Report{Violations: st.violations}
	if err := printReport(&buf, report, nil, "sarif"); err != nil {
		return err
	}
	return st.decode(buf.Bytes())
}

func (st *sarifState) levelsShouldBe(list string) error {
	want := quoted(list)
	results, err := st.results()
	if err != nil {
		return err
	}
	if len(results) != len(want) {
		return fmt.Errorf("got %d results, want %d", len(results), len(want))
	}
	for i, r := range results {
		if got := r.(map[string]any)["level"]; got != want[i] {
			return fmt.Errorf("result %d level = %v, want %q", i+1, got, want[i])
		}
	}
	return nil
}
