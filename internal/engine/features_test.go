package engine

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
)

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		ScenarioInitializer: InitializeScenario,
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"../../features"},
			Strict:   true,
			TestingT: t,
		},
	}

	if suite.Run() != 0 {
		t.Fatal("non-zero status returned, failed to run feature tests")
	}
}

// scenarioState holds the state for a single scenario. godog calls
// InitializeScenario fresh for each scenario, so a new state is created
// per run and scenarios never share data.
type scenarioState struct {
	rules       []*Rule
	manifest    string
	checkStatus bool
	violations  []Violation

	// exceptions-related state (features/core/exceptions.feature).
	exceptionsYAML    string
	parsedExceptions  []Exception
	parseErr          error
	exception         Exception
	exceptions        []Exception
	namespace, name   string
	now               time.Time
	scoringViolations []Violation
}

func InitializeScenario(ctx *godog.ScenarioContext) {
	s := &scenarioState{}

	ctx.Given(`^the rule "([^"]*)" is loaded$`, s.theRuleIsLoaded)
	ctx.Given(`^the following Kubernetes manifests?:$`, s.theFollowingKubernetesManifest)
	ctx.Given(`^status checks are enabled$`, func() { s.checkStatus = true })
	ctx.When(`^I scan the manifests?$`, s.iScanTheManifest)
	ctx.Then(`^the violation should come from "([^"]*)"$`, s.theViolationShouldComeFrom)
	ctx.Given(`^graph checks are enabled$`, func() {})
	ctx.When(`^I scan the manifests? as a connected graph$`, s.iScanTheManifestsAsAGraph)
	ctx.Then(`^the violation should explain that no Pod matches the Service's selector$`, func() error {
		return s.theViolationMessageShouldContain("selects no Pod")
	})
	ctx.Then(`^the scan should report (\d+) violations?$`, s.theScanShouldReportViolations)
	ctx.Then(`^the violation should reference rule "([^"]*)"$`, s.theViolationShouldReferenceRule)
	ctx.Then(`^the violation message should contain "([^"]*)"$`, s.theViolationMessageShouldContain)
	ctx.Then(`^the violation message should not contain "([^"]*)"$`, s.theViolationMessageShouldNotContain)
	ctx.Then(`^the violation severity should be "([^"]*)"$`, s.theViolationSeverityShouldBe)
	ctx.Then(`^the report score should be (\d+)$`, s.theReportScoreShouldBe)

	ctx.Given(`^the following exceptions YAML:$`, s.theFollowingExceptionsYAML)
	ctx.When(`^I parse the exceptions$`, s.iParseTheExceptions)
	ctx.Then(`^parsing should succeed$`, s.parsingShouldSucceed)
	ctx.Then(`^parsing should fail$`, s.parsingShouldFail)
	ctx.Then(`^there should be (\d+) exceptions?$`, s.thereShouldBeNExceptions)
	ctx.Then(`^exception (\d+) should have (ruleId|namespace|name|reason|link|acknowledgedBy|expires) "([^"]*)"$`, s.exceptionShouldHaveField)

	ctx.Given(`^an exception for rule "([^"]*)" in namespace "([^"]*)" named "([^"]*)"$`, s.anExceptionForRuleInNamespaceNamed)
	ctx.Given(`^an exception for rule "([^"]*)" that expires "([^"]*)"$`, s.anExceptionForRuleThatExpires)
	ctx.Given(`^the current time is "([^"]*)"$`, s.theCurrentTimeIs)
	ctx.Then(`^it should match rule "([^"]*)" in namespace "([^"]*)" named "([^"]*)"$`, s.itShouldMatch)
	ctx.Then(`^it should not match rule "([^"]*)" in namespace "([^"]*)" named "([^"]*)"$`, s.itShouldNotMatch)

	ctx.Given(`^the following violations for namespace "([^"]*)" named "([^"]*)":$`, s.theFollowingViolationsForNamespaceNamed)
	ctx.Given(`^an exception for rule "([^"]*)" with reason "([^"]*)" and link "([^"]*)"$`, s.anExceptionForRuleWithReasonAndLink)
	ctx.When(`^I acknowledge the violations$`, s.iAcknowledgeTheViolations)
	ctx.Then(`^violation (\d+) should be acknowledged with reason "([^"]*)" and link "([^"]*)"$`, s.violationShouldBeAcknowledgedWithReasonAndLink)
	ctx.Then(`^violation (\d+) should not be acknowledged$`, s.violationShouldNotBeAcknowledged)

	ctx.Given(`^the following violations, with acknowledgement:$`, s.theFollowingViolationsWithAcknowledgement)
	ctx.When(`^I compute the scoring violations without affecting score$`, s.iComputeTheScoringViolationsWithoutAffectingScore)
	ctx.When(`^I compute the scoring violations affecting score$`, s.iComputeTheScoringViolationsAffectingScore)
	ctx.Then(`^the scoring violations should be exactly:$`, s.theScoringViolationsShouldBeExactly)
}

func (s *scenarioState) theRuleIsLoaded(ruleID string) error {
	rule, err := LoadRule("../../rules", ruleID)
	if err != nil {
		return err
	}
	s.rules = append(s.rules, rule)
	return nil
}

func (s *scenarioState) theFollowingKubernetesManifest(manifest string) error {
	s.manifest = manifest
	return nil
}

func (s *scenarioState) iScanTheManifest() error {
	resources, err := ParseResources([]byte(s.manifest))
	if err != nil {
		return err
	}

	s.violations = nil
	for _, resource := range resources {
		for _, rule := range s.rules {
			s.violations = append(s.violations, EvaluateWith(rule, resource, EvalOptions{CheckStatus: s.checkStatus})...)
		}
	}
	return nil
}

func (s *scenarioState) theViolationShouldComeFrom(sources string) error {
	if len(s.violations) != 1 {
		return fmt.Errorf("want exactly 1 violation, got %d: %+v", len(s.violations), s.violations)
	}
	if got := strings.Join(s.violations[0].Sources, ","); got != sources {
		return fmt.Errorf("violation sources = %q, want %q", got, sources)
	}
	return nil
}

// iScanTheManifestsAsAGraph scans every resource with the others in view,
// as xscan files --graph does.
func (s *scenarioState) iScanTheManifestsAsAGraph() error {
	resources, err := ParseResources([]byte(s.manifest))
	if err != nil {
		return err
	}
	graph := NewGraph(resources)
	s.violations = nil
	for _, resource := range resources {
		for _, rule := range s.rules {
			s.violations = append(s.violations, EvaluateWith(rule, resource, EvalOptions{Graph: graph})...)
		}
	}
	return nil
}

func (s *scenarioState) theScanShouldReportViolations(count int) error {
	if len(s.violations) != count {
		return fmt.Errorf("expected %d violations, got %d: %+v", count, len(s.violations), s.violations)
	}
	return nil
}

func (s *scenarioState) theViolationShouldReferenceRule(ruleID string) error {
	for _, v := range s.violations {
		if v.RuleID == ruleID {
			return nil
		}
	}
	return fmt.Errorf("no violation referencing rule %q, got: %+v", ruleID, s.violations)
}

func (s *scenarioState) theViolationMessageShouldContain(text string) error {
	if len(s.violations) != 1 {
		return fmt.Errorf("want exactly 1 violation, got %d: %+v", len(s.violations), s.violations)
	}
	if !strings.Contains(s.violations[0].Message, text) {
		return fmt.Errorf("message %q doesn't contain %q", s.violations[0].Message, text)
	}
	return nil
}

func (s *scenarioState) theViolationMessageShouldNotContain(text string) error {
	for _, v := range s.violations {
		if strings.Contains(v.Message, text) {
			return fmt.Errorf("message %q contains %q", v.Message, text)
		}
	}
	return nil
}

func (s *scenarioState) theViolationSeverityShouldBe(severity string) error {
	for _, v := range s.violations {
		if v.Severity == severity {
			return nil
		}
	}
	return fmt.Errorf("no violation with severity %q, got: %+v", severity, s.violations)
}

func (s *scenarioState) theReportScoreShouldBe(want int) error {
	got := NewReport(s.violations).Score
	if got != want {
		return fmt.Errorf("expected score %d, got %d: %+v", want, got, s.violations)
	}
	return nil
}

func (s *scenarioState) theFollowingExceptionsYAML(yamlText string) error {
	s.exceptionsYAML = yamlText
	return nil
}

func (s *scenarioState) iParseTheExceptions() error {
	s.parsedExceptions, s.parseErr = ParseExceptions(s.exceptionsYAML)
	return nil
}

func (s *scenarioState) parsingShouldSucceed() error {
	if s.parseErr != nil {
		return fmt.Errorf("expected parsing to succeed, got: %v", s.parseErr)
	}
	return nil
}

func (s *scenarioState) parsingShouldFail() error {
	if s.parseErr == nil {
		return fmt.Errorf("expected parsing to fail, got no error")
	}
	return nil
}

func (s *scenarioState) thereShouldBeNExceptions(count int) error {
	if len(s.parsedExceptions) != count {
		return fmt.Errorf("expected %d exceptions, got %d: %+v", count, len(s.parsedExceptions), s.parsedExceptions)
	}
	return nil
}

func (s *scenarioState) exceptionShouldHaveField(index int, field, want string) error {
	if index < 1 || index > len(s.parsedExceptions) {
		return fmt.Errorf("no exception %d, only have %d exceptions", index, len(s.parsedExceptions))
	}
	e := s.parsedExceptions[index-1]

	var got string
	switch field {
	case "ruleId":
		got = e.RuleID
	case "namespace":
		got = e.Namespace
	case "name":
		got = e.Name
	case "reason":
		got = e.Reason
	case "link":
		got = e.Link
	case "acknowledgedBy":
		got = e.AcknowledgedBy
	case "expires":
		got = e.Expires
	}
	if got != want {
		return fmt.Errorf("exception %d: %s = %q, want %q", index, field, got, want)
	}
	return nil
}

func (s *scenarioState) anExceptionForRuleInNamespaceNamed(ruleID, namespace, name string) error {
	s.exception = Exception{RuleID: ruleID, Namespace: namespace, Name: name}
	return nil
}

func (s *scenarioState) anExceptionForRuleThatExpires(ruleID, expires string) error {
	s.exception = Exception{RuleID: ruleID, Expires: expires}
	return nil
}

func (s *scenarioState) theCurrentTimeIs(timestamp string) error {
	now, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		return fmt.Errorf("parsing current time: %w", err)
	}
	s.now = now
	return nil
}

// matchNow is the "now" used for exception matching: the explicit "current
// time" set by a scenario, or time.Now() when a scenario doesn't care about
// the exact time (ordinary, non-expiry matching).
func (s *scenarioState) matchNow() time.Time {
	if s.now.IsZero() {
		return time.Now()
	}
	return s.now
}

func (s *scenarioState) itShouldMatch(ruleID, namespace, name string) error {
	if !s.exception.Matches(ruleID, namespace, name, s.matchNow()) {
		return fmt.Errorf("expected exception %+v to match rule %q in namespace %q named %q", s.exception, ruleID, namespace, name)
	}
	return nil
}

func (s *scenarioState) itShouldNotMatch(ruleID, namespace, name string) error {
	if s.exception.Matches(ruleID, namespace, name, s.matchNow()) {
		return fmt.Errorf("expected exception %+v not to match rule %q in namespace %q named %q", s.exception, ruleID, namespace, name)
	}
	return nil
}

func (s *scenarioState) theFollowingViolationsForNamespaceNamed(namespace, name string, table *godog.Table) error {
	s.namespace = namespace
	s.name = name

	var violations []Violation
	for _, row := range table.Rows[1:] {
		violations = append(violations, Violation{RuleID: row.Cells[0].Value})
	}
	s.violations = violations
	return nil
}

func (s *scenarioState) anExceptionForRuleWithReasonAndLink(ruleID, reason, link string) error {
	s.exceptions = []Exception{{RuleID: ruleID, Reason: reason, Link: link}}
	return nil
}

func (s *scenarioState) iAcknowledgeTheViolations() error {
	AcknowledgeViolations(s.violations, s.exceptions, s.namespace, s.name, s.matchNow())
	return nil
}

func (s *scenarioState) violationAt(index int) (*Violation, error) {
	if index < 1 || index > len(s.violations) {
		return nil, fmt.Errorf("no violation %d, only have %d violations", index, len(s.violations))
	}
	return &s.violations[index-1], nil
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

func (s *scenarioState) theFollowingViolationsWithAcknowledgement(table *godog.Table) error {
	var violations []Violation
	for _, row := range table.Rows[1:] {
		ack, err := strconv.ParseBool(row.Cells[1].Value)
		if err != nil {
			return fmt.Errorf("parsing acknowledged column %q: %w", row.Cells[1].Value, err)
		}
		violations = append(violations, Violation{RuleID: row.Cells[0].Value, Acknowledged: ack})
	}
	s.violations = violations
	return nil
}

func (s *scenarioState) iComputeTheScoringViolationsWithoutAffectingScore() error {
	s.scoringViolations = ScoringViolations(s.violations, false)
	return nil
}

func (s *scenarioState) iComputeTheScoringViolationsAffectingScore() error {
	s.scoringViolations = ScoringViolations(s.violations, true)
	return nil
}

func (s *scenarioState) theScoringViolationsShouldBeExactly(table *godog.Table) error {
	var want []string
	for _, row := range table.Rows[1:] {
		want = append(want, row.Cells[0].Value)
	}

	var got []string
	for _, v := range s.scoringViolations {
		got = append(got, v.RuleID)
	}

	if len(got) != len(want) {
		return fmt.Errorf("scoring violations = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			return fmt.Errorf("scoring violations = %v, want %v", got, want)
		}
	}
	return nil
}
