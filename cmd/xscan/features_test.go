package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cucumber/godog"
	"github.com/openchack/xscan/internal/engine"
)

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		ScenarioInitializer: InitializeScenario,
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"features"},
			Strict:   true,
			TestingT: t,
		},
	}

	if suite.Run() != 0 {
		t.Fatal("non-zero status returned, failed to run feature tests")
	}
}

// scenarioState holds the state for a single scenario. InitializeScenario is
// called fresh for each scenario, so a new state (and a new temp dir) is
// created per run and scenarios never share data or files.
type scenarioState struct {
	dir   string
	files map[string]string // name given in Gherkin -> absolute path under dir

	stdin          string
	stdout, stderr bytes.Buffer
	exitCode       int

	report        engine.Report
	reportDecoded bool

	cluster *fakeCluster
}

func InitializeScenario(ctx *godog.ScenarioContext) {
	s := &scenarioState{files: map[string]string{}}

	dir, err := os.MkdirTemp("", "xscan-cli-features-*")
	if err != nil {
		panic(err) // can't reasonably recover from a broken temp dir in a test helper
	}
	s.dir = dir
	ctx.After(func(c context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		_ = os.RemoveAll(dir) // best-effort cleanup; a failure here shouldn't mask the scenario's own result
		return c, err
	})

	ctx.Given(`^a manifest file "([^"]*)":$`, s.aFileNamed)
	ctx.Given(`^an exceptions file "([^"]*)":$`, s.aFileNamed)
	ctx.Given(`^a rule file "([^"]*)":$`, s.aRuleFile)
	ctx.Given(`^stdin contains:$`, s.stdinContains)
	registerClusterSteps(ctx, s)
	registerRulesSteps(ctx, s)
	registerSARIFSteps(ctx, s)
	registerCompletionSteps(ctx, s)
	ctx.When(`^I run xscan with args "([^"]*)"$`, s.iRunXscanWithArgs)
	ctx.Then(`^the exit code should be (\d+)$`, s.theExitCodeShouldBe)
	ctx.Then(`^stdout should contain "([^"]*)"$`, s.stdoutShouldContain)
	ctx.Then(`^stdout should not contain "([^"]*)"$`, s.stdoutShouldNotContain)
	ctx.Then(`^stderr should start with "((?:[^"\\]|\\.)*)"$`, s.stderrShouldStartWith)
	ctx.Then(`^stderr should contain "([^"]*)"$`, s.stderrShouldContain)
	ctx.Then(`^the report should have (\d+) violations?$`, s.theReportShouldHaveViolations)
	ctx.Then(`^the report score should be (\d+)$`, s.theReportScoreShouldBe)
	ctx.Then(`^violation (\d+) should be acknowledged with reason "([^"]*)" and link "([^"]*)"$`, s.violationShouldBeAcknowledgedWithReasonAndLink)
	ctx.Then(`^violation (\d+) should not be acknowledged$`, s.violationShouldNotBeAcknowledged)
	ctx.Then(`^violation (\d+) should be about "([^"]*)" "([^"]*)" "([^"]*)" "([^"]*)"$`, s.violationShouldBeAbout)
	ctx.Then(`^the violation of rule "([^"]*)" should link to "([^"]*)"$`, s.theViolationOfRuleShouldLinkTo)
	ctx.Then(`^violation (\d+) should be located in "([^"]*)" at line (\d+)$`, s.violationShouldBeLocatedAt)
	ctx.Then(`^violation (\d+) should have no location$`, s.violationShouldHaveNoLocation)
}

// aFileNamed writes content (a manifest or an exceptions file, both just
// plain text as far as this step cares) to name under the scenario's temp
// dir, and remembers it so iRunXscanWithArgs can resolve the same name to
// its real path.
func (s *scenarioState) aFileNamed(name, content string) error {
	path := filepath.Join(s.dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return err
	}
	s.files[name] = path
	// A file in a directory registers the directory too ("base" for
	// "base/pod.yaml"), and "." is the scenario's directory.
	if dir, _, nested := strings.Cut(name, "/"); nested {
		s.files[dir] = filepath.Join(s.dir, dir)
	}
	s.files["."] = s.dir
	return nil
}

// aRuleFile writes a rule to name, a path under a rules directory such as
// "my-rules/kubernetes/Pod/x.yaml", and registers that directory ("my-rules")
// so --rules-dir my-rules resolves to it.
func (s *scenarioState) aRuleFile(name, content string) error {
	path := filepath.Join(s.dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return err
	}
	root, _, _ := strings.Cut(name, "/")
	s.files[root] = filepath.Join(s.dir, root)
	return nil
}

// stdinContains sets what the next iRunXscanWithArgs feeds xscan on stdin.
func (s *scenarioState) stdinContains(content *godog.DocString) error {
	s.stdin = content.Content
	return nil
}

// iRunXscanWithArgs splits argsLine on whitespace and resolves any token
// that matches a file written via aFileNamed to its real temp-dir path —
// the Gherkin text itself never needs to know the temp dir. Tokens that
// aren't a known file name (flags, flag values, or a deliberately
// unregistered/missing file name) are passed through verbatim.
func (s *scenarioState) iRunXscanWithArgs(argsLine string) error {
	var args []string
	if argsLine != "" {
		for _, tok := range strings.Fields(argsLine) {
			if path, ok := s.files[tok]; ok {
				tok = path
			}
			args = append(args, tok)
		}
	}

	s.stdout.Reset()
	s.stderr.Reset()
	s.reportDecoded = false
	s.exitCode = run(args, strings.NewReader(s.stdin), &s.stdout, &s.stderr)
	return nil
}

func (s *scenarioState) theExitCodeShouldBe(want int) error {
	if s.exitCode != want {
		return fmt.Errorf("exit code = %d, want %d\nstdout: %s\nstderr: %s", s.exitCode, want, s.stdout.String(), s.stderr.String())
	}
	return nil
}

func (s *scenarioState) stdoutShouldContain(want string) error {
	if !strings.Contains(s.stdout.String(), want) {
		return fmt.Errorf("stdout does not contain %q: %s", want, s.stdout.String())
	}
	return nil
}

func (s *scenarioState) stdoutShouldNotContain(unwanted string) error {
	if strings.Contains(s.stdout.String(), unwanted) {
		return fmt.Errorf("stdout contains %q: %s", unwanted, s.stdout.String())
	}
	return nil
}

func (s *scenarioState) stderrShouldContain(want string) error {
	if !strings.Contains(s.stderr.String(), want) {
		return fmt.Errorf("stderr does not contain %q: %s", want, s.stderr.String())
	}
	return nil
}

// stderrShouldStartWith takes want as written in Gherkin, where \" is a
// literal quote.
func (s *scenarioState) stderrShouldStartWith(want string) error {
	want = strings.ReplaceAll(want, `\"`, `"`)
	if !strings.HasPrefix(s.stderr.String(), want) {
		return fmt.Errorf("stderr does not start with %q: %s", want, s.stderr.String())
	}
	return nil
}

// decodeReport lazily decodes stdout as a JSON report — only scenarios that
// assert on report contents run with -format json in the first place.
func (s *scenarioState) decodeReport() error {
	if s.reportDecoded {
		return nil
	}
	if err := json.Unmarshal(s.stdout.Bytes(), &s.report); err != nil {
		return fmt.Errorf("decoding JSON report: %w\n%s", err, s.stdout.String())
	}
	s.reportDecoded = true
	return nil
}

func (s *scenarioState) theReportShouldHaveViolations(count int) error {
	if err := s.decodeReport(); err != nil {
		return err
	}
	if len(s.report.Violations) != count {
		return fmt.Errorf("expected %d violations, got %d: %+v", count, len(s.report.Violations), s.report.Violations)
	}
	return nil
}

func (s *scenarioState) theReportScoreShouldBe(want int) error {
	if err := s.decodeReport(); err != nil {
		return err
	}
	if s.report.Score != want {
		return fmt.Errorf("report score = %d, want %d", s.report.Score, want)
	}
	return nil
}

func (s *scenarioState) violationAt(index int) (*engine.Violation, error) {
	if err := s.decodeReport(); err != nil {
		return nil, err
	}
	if index < 1 || index > len(s.report.Violations) {
		return nil, fmt.Errorf("no violation %d, only have %d violations", index, len(s.report.Violations))
	}
	return &s.report.Violations[index-1], nil
}

func (s *scenarioState) violationShouldBeAcknowledgedWithReasonAndLink(index int, reason, link string) error {
	v, err := s.violationAt(index)
	if err != nil {
		return err
	}
	if !v.Acknowledged {
		return fmt.Errorf("violation %d: expected it to be acknowledged", index)
	}
	if v.AckReason != reason {
		return fmt.Errorf("violation %d: AckReason = %q, want %q", index, v.AckReason, reason)
	}
	if v.AckLink != link {
		return fmt.Errorf("violation %d: AckLink = %q, want %q", index, v.AckLink, link)
	}
	return nil
}

func (s *scenarioState) violationShouldNotBeAcknowledged(index int) error {
	v, err := s.violationAt(index)
	if err != nil {
		return err
	}
	if v.Acknowledged {
		return fmt.Errorf("violation %d: expected it to remain unacknowledged", index)
	}
	return nil
}

func (s *scenarioState) violationShouldBeAbout(index int, apiVersion, kind, namespace, name string) error {
	v, err := s.violationAt(index)
	if err != nil {
		return err
	}
	want := engine.ResourceRef{APIVersion: apiVersion, Kind: kind, Namespace: namespace, Name: name}
	if v.Resource == nil || *v.Resource != want {
		return fmt.Errorf("violation %d: resource = %+v, want %+v", index, v.Resource, want)
	}
	return nil
}

func (s *scenarioState) violationShouldBeLocatedAt(index int, file string, line int) error {
	v, err := s.violationAt(index)
	if err != nil {
		return err
	}
	want := engine.Location{File: s.files[file], Line: line}
	if v.Location == nil || *v.Location != want {
		return fmt.Errorf("violation %d: location = %+v, want %+v", index, v.Location, want)
	}
	return nil
}

func (s *scenarioState) violationShouldHaveNoLocation(index int) error {
	v, err := s.violationAt(index)
	if err != nil {
		return err
	}
	if v.Location != nil {
		return fmt.Errorf("violation %d: location = %+v, want none", index, v.Location)
	}
	return nil
}

// theViolationOfRuleShouldLinkTo checks the JSON report's violation for
// ruleID lists link among its remediation links.
func (s *scenarioState) theViolationOfRuleShouldLinkTo(ruleID, link string) error {
	if err := s.decodeReport(); err != nil {
		return err
	}
	for _, v := range s.report.Violations {
		if v.RuleID != ruleID {
			continue
		}
		for _, l := range v.Links {
			if l == link {
				return nil
			}
		}
		return fmt.Errorf("violation of %s: links = %q, want it to include %q", ruleID, v.Links, link)
	}
	return fmt.Errorf("no violation of %s in %+v", ruleID, s.report.Violations)
}
