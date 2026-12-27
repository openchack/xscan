package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/cucumber/godog"
	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/engine"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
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
// called fresh for each scenario, so a new state is created per run and
// scenarios never share data.
type scenarioState struct {
	store    *Store
	excStore *ExceptionStore // left nil unless a scenario configures exceptions, to also exercise the "feature disabled" nil case

	rec  *httptest.ResponseRecorder
	resp violationsResponse

	pendingConfigMaps map[types.NamespacedName]*corev1.ConfigMap
	reconciled        []engine.Exception

	builtinRules  bool
	rulesSelector labels.Selector
	rulesClient   client.Client
	ruleStore     *RuleStore
	ruleChanges   int

	excSelector labels.Selector
	ruleStatus  *RuleStatus

	metrics []metricdata.Metrics
}

func InitializeScenario(ctx *godog.ScenarioContext) {
	s := &scenarioState{store: NewStore()}

	ctx.Given(`^the store has these violations for namespace "([^"]*)" named "([^"]*)":$`, s.theStoreHasTheseViolations)
	ctx.Given(`^exceptions ConfigMap "([^"]*)" in namespace "([^"]*)" has these exceptions:$`, s.exceptionsConfigMapHasTheseExceptions)
	ctx.When(`^exceptions ConfigMap "([^"]*)" in namespace "([^"]*)" is removed$`, s.exceptionsConfigMapIsRemoved)
	ctx.Then(`^the exception store should have these exceptions:$`, s.theExceptionStoreShouldHaveTheseExceptions)

	ctx.When(`^I GET /violations with exceptions-affect-score (true|false)$`, s.iGETViolationsWith)
	ctx.Then(`^the response status should be (\d+)$`, s.theResponseStatusShouldBe)
	ctx.Then(`^the response header "([^"]*)" should be "([^"]*)"$`, s.theResponseHeaderShouldBe)
	ctx.Then(`^the response score should be (\d+)$`, s.theResponseScoreShouldBe)
	ctx.Then(`^the response should have (\d+) results?$`, s.theResponseShouldHaveResults)
	ctx.Then(`^result (\d+) should be for namespace "([^"]*)" named "([^"]*)"$`, s.resultShouldBeForNamespaceNamed)
	ctx.Then(`^violation (\d+) should reference rule "([^"]*)"$`, s.violationShouldReferenceRule)
	ctx.Then(`^violation (\d+) should be acknowledged$`, s.violationShouldBeAcknowledged)
	ctx.Then(`^violation (\d+) should be acknowledged with reason "([^"]*)" and link "([^"]*)"$`, s.violationShouldBeAcknowledgedWithReasonAndLink)
	ctx.Then(`^violation (\d+) should not be acknowledged$`, s.violationShouldNotBeAcknowledged)

	ctx.Given(`^a ConfigMap "([^"]*)" in namespace "([^"]*)" with key "([^"]*)":$`, s.aConfigMapWithKey)
	ctx.When(`^I reconcile the ConfigMap "([^"]*)" in namespace "([^"]*)"$`, s.iReconcileTheConfigMap)
	ctx.Then(`^the reconciled exceptions should be:$`, s.theReconciledExceptionsShouldBe)
	ctx.Then(`^the reconciled exceptions should be empty$`, s.theReconciledExceptionsShouldBeEmpty)

	ctx.Given(`^the built-in rules are (enabled|disabled)$`, s.theBuiltinRulesAre)
	ctx.Given(`^the rules ConfigMap selector is "([^"]*)"$`, s.theRulesConfigMapSelectorIs)
	ctx.When(`^I reconcile the rules ConfigMap "([^"]*)" in namespace "([^"]*)"$`, s.iReconcileTheRulesConfigMap)
	ctx.When(`^the ConfigMap "([^"]*)" in namespace "([^"]*)" is deleted$`, s.theConfigMapIsDeleted)
	ctx.Then(`^the active rules should include "([^"]*)"$`, s.theActiveRulesShouldInclude)
	ctx.Then(`^the active rules should not include "([^"]*)"$`, s.theActiveRulesShouldNotInclude)
	ctx.Then(`^the active rules should be exactly:$`, s.theActiveRulesShouldBeExactly)
	ctx.Then(`^the active rule "([^"]*)" should have severity "([^"]*)"$`, s.theActiveRuleShouldHaveSeverity)
	ctx.Then(`^there should be a rule problem for ConfigMap "([^"]*)" key "([^"]*)" mentioning "([^"]*)"$`, s.thereShouldBeARuleProblem)
	ctx.Then(`^there should be no rule problems$`, s.thereShouldBeNoRuleProblems)
	ctx.Then(`^the rules should have changed (\d+) times?$`, s.theRulesShouldHaveChanged)

	ctx.Given(`^the exceptions ConfigMap selector is "([^"]*)"$`, s.theExceptionsConfigMapSelectorIs)
	ctx.Given(`^the ConfigMap "([^"]*)" in namespace "([^"]*)" has label "([^"=]*)=([^"]*)"$`, s.theConfigMapHasLabel)
	ctx.Given(`^the controller has these rule problems:$`, s.theControllerHasTheseRuleProblems)
	ctx.Given(`^the controller has (\d+) active rules and these rule problems:$`, s.theControllerHasActiveRulesAndProblems)
	ctx.Then(`^the response should have (\d+) rule errors?$`, s.theResponseShouldHaveRuleErrors)
	ctx.Then(`^rule error (\d+) should be for ConfigMap "([^"]*)" key "([^"]*)"$`, s.ruleErrorShouldBeFor)
	ctx.Then(`^the response body should not contain "([^"]*)"$`, s.theResponseBodyShouldNotContain)

	ctx.When(`^metrics are collected with exceptions-affect-score (true|false)$`, s.metricsAreCollectedWith)
	ctx.Then(`^metric "([^"]*)" should be (\d+)$`, s.metricShouldBe)
	ctx.Then(`^metric "([^"]*)" with severity "([^"]*)" should be (\d+)$`, s.metricWithSeverityShouldBe)
	ctx.Then(`^metric "([^"]*)" with severity "([^"]*)" should not be reported$`, s.metricWithSeverityShouldNotBeReported)
}

// exceptionFieldsFromTable builds one engine.Exception per data row, reading
// column values by header name (ruleId/namespace/name/reason/link/expires)
// so the same helper works whether a scenario's table lists every field or
// just the ones it cares about.
func exceptionFieldsFromTable(table *godog.Table) []engine.Exception {
	col := map[string]int{}
	for i, c := range table.Rows[0].Cells {
		col[c.Value] = i
	}

	var exceptions []engine.Exception
	for _, row := range table.Rows[1:] {
		var e engine.Exception
		for field, idx := range col {
			val := row.Cells[idx].Value
			switch field {
			case "ruleId":
				e.RuleID = val
			case "namespace":
				e.Namespace = val
			case "name":
				e.Name = val
			case "reason":
				e.Reason = val
			case "link":
				e.Link = val
			case "expires":
				e.Expires = val
			}
		}
		exceptions = append(exceptions, e)
	}
	return exceptions
}

func (s *scenarioState) theStoreHasTheseViolations(namespace, name string, table *godog.Table) error {
	col := map[string]int{}
	for i, c := range table.Rows[0].Cells {
		col[c.Value] = i
	}

	var violations []engine.Violation
	for _, row := range table.Rows[1:] {
		var v engine.Violation
		for field, idx := range col {
			val := row.Cells[idx].Value
			switch field {
			case "ruleId":
				v.RuleID = val
			case "severity":
				v.Severity = val
			case "message":
				v.Message = val
			}
		}
		violations = append(violations, v)
	}

	s.store.Set(types.NamespacedName{Namespace: namespace, Name: name}, violations)
	return nil
}

func (s *scenarioState) exceptionsConfigMapHasTheseExceptions(name, namespace string, table *godog.Table) error {
	if s.excStore == nil {
		s.excStore = NewExceptionStore()
	}
	s.excStore.Set(types.NamespacedName{Namespace: namespace, Name: name}, exceptionFieldsFromTable(table))
	return nil
}

func (s *scenarioState) exceptionsConfigMapIsRemoved(name, namespace string) error {
	if s.excStore == nil {
		s.excStore = NewExceptionStore()
	}
	s.excStore.Set(types.NamespacedName{Namespace: namespace, Name: name}, nil)
	return nil
}

func (s *scenarioState) theExceptionStoreShouldHaveTheseExceptions(table *godog.Table) error {
	want := exceptionFieldsFromTable(table)

	var got []engine.Exception
	if s.excStore != nil {
		got = s.excStore.All()
	}

	if len(got) != len(want) {
		return fmt.Errorf("exception store = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].RuleID != want[i].RuleID {
			return fmt.Errorf("exception store = %+v, want %+v", got, want)
		}
	}
	return nil
}

func (s *scenarioState) iGETViolationsWith(affectScoreStr string) error {
	affectScore, err := strconv.ParseBool(affectScoreStr)
	if err != nil {
		return err
	}

	req := httptest.NewRequest(http.MethodGet, "/violations", nil)
	rec := httptest.NewRecorder()
	violationsHandler(s.store, s.excStore, affectScore, s.ruleStatus).ServeHTTP(rec, req)
	s.rec = rec

	if err := json.Unmarshal(rec.Body.Bytes(), &s.resp); err != nil {
		return fmt.Errorf("decoding response: %w\n%s", err, rec.Body.String())
	}
	return nil
}

func (s *scenarioState) theResponseStatusShouldBe(code int) error {
	if s.rec.Code != code {
		return fmt.Errorf("status = %d, want %d", s.rec.Code, code)
	}
	return nil
}

func (s *scenarioState) theResponseHeaderShouldBe(header, want string) error {
	if got := s.rec.Header().Get(header); got != want {
		return fmt.Errorf("header %s = %q, want %q", header, got, want)
	}
	return nil
}

func (s *scenarioState) theResponseScoreShouldBe(score int) error {
	if s.resp.Score != score {
		return fmt.Errorf("score = %d, want %d", s.resp.Score, score)
	}
	return nil
}

func (s *scenarioState) theResponseShouldHaveResults(count int) error {
	if len(s.resp.Results) != count {
		return fmt.Errorf("results = %+v, want %d result(s)", s.resp.Results, count)
	}
	return nil
}

func (s *scenarioState) resultShouldBeForNamespaceNamed(index int, namespace, name string) error {
	if index < 1 || index > len(s.resp.Results) {
		return fmt.Errorf("no result %d, only have %d results", index, len(s.resp.Results))
	}
	r := s.resp.Results[index-1]
	if r.Namespace != namespace || r.Name != name {
		return fmt.Errorf("result %d = %s/%s, want %s/%s", index, r.Namespace, r.Name, namespace, name)
	}
	return nil
}

// violationAt looks up a violation by 1-based index within the response's
// first result — every scenario in this suite seeds exactly one watched
// object, so there's never a second result to disambiguate against.
func (s *scenarioState) violationAt(index int) (*engine.Violation, error) {
	if len(s.resp.Results) == 0 {
		return nil, fmt.Errorf("no results to find violation %d in", index)
	}
	violations := s.resp.Results[0].Violations
	if index < 1 || index > len(violations) {
		return nil, fmt.Errorf("no violation %d, only have %d violations", index, len(violations))
	}
	return &violations[index-1], nil
}

func (s *scenarioState) violationShouldReferenceRule(index int, ruleID string) error {
	v, err := s.violationAt(index)
	if err != nil {
		return err
	}
	if v.RuleID != ruleID {
		return fmt.Errorf("violation %d: RuleID = %q, want %q", index, v.RuleID, ruleID)
	}
	return nil
}

func (s *scenarioState) violationShouldBeAcknowledged(index int) error {
	v, err := s.violationAt(index)
	if err != nil {
		return err
	}
	if !v.Acknowledged {
		return fmt.Errorf("violation %d: expected it to be acknowledged", index)
	}
	return nil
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

// aConfigMapWithKey builds up pending ConfigMaps across one or more Given
// steps (a scenario may list several keys on the same ConfigMap, e.g. one
// good and one malformed, or several ConfigMaps), to be reconciled against
// a fake client by iReconcileTheConfigMap or iReconcileTheRulesConfigMap.
func (s *scenarioState) aConfigMapWithKey(name, namespace, key, value string) error {
	if s.pendingConfigMaps == nil {
		s.pendingConfigMaps = map[types.NamespacedName]*corev1.ConfigMap{}
	}
	nn := types.NamespacedName{Namespace: namespace, Name: name}
	cm, ok := s.pendingConfigMaps[nn]
	if !ok {
		cm = &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Data:       map[string]string{},
		}
		s.pendingConfigMaps[nn] = cm
	}
	cm.Data[key] = value
	return nil
}

func (s *scenarioState) fakeClientWithPendingConfigMaps() client.Client {
	builder := fake.NewClientBuilder().WithScheme(scheme.Scheme)
	for _, cm := range s.pendingConfigMaps {
		builder = builder.WithObjects(cm.DeepCopy())
	}
	return builder.Build()
}

// iReconcileTheConfigMap runs an ExceptionsReconciler.Reconcile directly
// against a fake client (no real API server needed — ExceptionsReconciler
// has no namespace-object or discovery dependency). Omitting the Given step
// entirely (so no ConfigMap exists) exercises the "ConfigMap deleted"
// reconcile path.
func (s *scenarioState) iReconcileTheConfigMap(name, namespace string) error {
	c := s.fakeClientWithPendingConfigMaps()

	var captured []engine.Exception
	seen := false
	reconciler := &ExceptionsReconciler{
		Client:   c,
		Selector: s.excSelector,
		OnResult: func(_ types.NamespacedName, exceptions []engine.Exception) {
			seen = true
			captured = exceptions
		},
	}

	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: namespace, Name: name}}
	if _, err := reconciler.Reconcile(context.Background(), req); err != nil {
		return err
	}
	if !seen {
		return fmt.Errorf("expected OnResult to be called")
	}
	s.reconciled = captured
	return nil
}

func (s *scenarioState) theReconciledExceptionsShouldBe(table *godog.Table) error {
	want := exceptionFieldsFromTable(table)
	if len(s.reconciled) != len(want) {
		return fmt.Errorf("reconciled exceptions = %+v, want %+v", s.reconciled, want)
	}
	for i := range want {
		if s.reconciled[i].RuleID != want[i].RuleID || s.reconciled[i].Reason != want[i].Reason {
			return fmt.Errorf("reconciled exceptions = %+v, want %+v", s.reconciled, want)
		}
	}
	return nil
}

func (s *scenarioState) theReconciledExceptionsShouldBeEmpty() error {
	if len(s.reconciled) != 0 {
		return fmt.Errorf("expected 0 reconciled exceptions, got %+v", s.reconciled)
	}
	return nil
}

// metricsAreCollectedWith registers the same observable gauges the running
// Controller would, against an in-memory ManualReader instead of a real OTLP
// exporter (the OTel SDK's own documented pattern for testing instrumentation
// synchronously), then collects once and flattens every ScopeMetrics' Metrics
// into s.metrics for the Then steps below to inspect.
func (s *scenarioState) metricsAreCollectedWith(affectScoreStr string) error {
	affectScore, err := strconv.ParseBool(affectScoreStr)
	if err != nil {
		return err
	}

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	if err := registerViolationMetrics(provider.Meter("features_test"), s.store, s.excStore, affectScore); err != nil {
		return err
	}
	if err := registerRuleMetrics(provider.Meter("features_test"), s.ruleStatus); err != nil {
		return err
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		return err
	}

	s.metrics = nil
	for _, sm := range rm.ScopeMetrics {
		s.metrics = append(s.metrics, sm.Metrics...)
	}

	return provider.Shutdown(context.Background())
}

// metricDataPoint finds the int64 gauge data point named name whose
// attributes exactly match want (nil means no attributes), reporting whether
// one was found at all — ok is false, not an error, when a data point is
// legitimately absent (e.g. a severity that was never reported), so callers
// can treat "not reported" as either a failure or the expected outcome.
func (s *scenarioState) metricDataPoint(name string, want map[string]string) (value int64, ok bool, err error) {
	for _, m := range s.metrics {
		if m.Name != name {
			continue
		}
		gauge, isGauge := m.Data.(metricdata.Gauge[int64])
		if !isGauge {
			return 0, false, fmt.Errorf("metric %q: Data is %T, want metricdata.Gauge[int64]", name, m.Data)
		}
		for _, dp := range gauge.DataPoints {
			if attributesMatch(dp.Attributes, want) {
				return dp.Value, true, nil
			}
		}
	}
	return 0, false, nil
}

func (s *scenarioState) metricShouldBe(name string, want int) error {
	got, ok, err := s.metricDataPoint(name, nil)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no data point found for metric %q", name)
	}
	if got != int64(want) {
		return fmt.Errorf("metric %q = %d, want %d", name, got, want)
	}
	return nil
}

func (s *scenarioState) metricWithSeverityShouldBe(name, severity string, want int) error {
	got, ok, err := s.metricDataPoint(name, map[string]string{"severity": severity})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no data point found for metric %q{severity=%s}", name, severity)
	}
	if got != int64(want) {
		return fmt.Errorf("metric %q{severity=%s} = %d, want %d", name, severity, got, want)
	}
	return nil
}

func (s *scenarioState) metricWithSeverityShouldNotBeReported(name, severity string) error {
	_, ok, err := s.metricDataPoint(name, map[string]string{"severity": severity})
	if err != nil {
		return err
	}
	if ok {
		return fmt.Errorf("expected no data point for metric %q{severity=%s}, but one was reported", name, severity)
	}
	return nil
}

func (s *scenarioState) theBuiltinRulesAre(state string) error {
	s.builtinRules = state == "enabled"
	return nil
}

func (s *scenarioState) theRulesConfigMapSelectorIs(selector string) error {
	sel, err := labels.Parse(selector)
	if err != nil {
		return err
	}
	s.rulesSelector = sel
	return nil
}

// iReconcileTheRulesConfigMap runs a RulesReconciler against a fake client
// holding every pending ConfigMap. The client and the RuleStore live for
// the whole scenario, so a scenario can reconcile, change the cluster
// (delete a ConfigMap) and reconcile again.
func (s *scenarioState) iReconcileTheRulesConfigMap(name, namespace string) error {
	if s.rulesClient == nil {
		s.rulesClient = s.fakeClientWithPendingConfigMaps()
	}
	if s.ruleStore == nil {
		var builtin []*engine.Rule
		if s.builtinRules {
			var err error
			if builtin, err = engine.LoadRules(xscan.DefaultRules()); err != nil {
				return err
			}
		}
		s.ruleStore = NewRuleStore(builtin)
	}

	reconciler := &RulesReconciler{
		Client:   s.rulesClient,
		Selector: s.rulesSelector,
		Store:    s.ruleStore,
		OnChange: func(context.Context) { s.ruleChanges++ },
	}
	req := ctrl.Request{NamespacedName: types.NamespacedName{Namespace: namespace, Name: name}}
	_, err := reconciler.Reconcile(context.Background(), req)
	return err
}

func (s *scenarioState) theConfigMapIsDeleted(name, namespace string) error {
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}}
	return s.rulesClient.Delete(context.Background(), cm)
}

func (s *scenarioState) activeRules() ([]*engine.Rule, []RuleProblem) {
	if s.ruleStore == nil {
		return nil, nil
	}
	return s.ruleStore.Effective()
}

func (s *scenarioState) activeRule(id string) *engine.Rule {
	rules, _ := s.activeRules()
	for _, r := range rules {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (s *scenarioState) theActiveRulesShouldInclude(id string) error {
	if s.activeRule(id) == nil {
		return fmt.Errorf("rule %q is not active", id)
	}
	return nil
}

func (s *scenarioState) theActiveRulesShouldNotInclude(id string) error {
	if s.activeRule(id) != nil {
		return fmt.Errorf("rule %q is active, want it not to be", id)
	}
	return nil
}

func (s *scenarioState) theActiveRulesShouldBeExactly(table *godog.Table) error {
	rules, _ := s.activeRules()
	var got, want []string
	for _, r := range rules {
		got = append(got, r.ID)
	}
	for _, row := range table.Rows[1:] {
		want = append(want, row.Cells[0].Value)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		return fmt.Errorf("active rules = %v, want %v", got, want)
	}
	return nil
}

func (s *scenarioState) theActiveRuleShouldHaveSeverity(id, severity string) error {
	r := s.activeRule(id)
	if r == nil {
		return fmt.Errorf("rule %q is not active", id)
	}
	if r.Severity != severity {
		return fmt.Errorf("rule %q severity = %q, want %q", id, r.Severity, severity)
	}
	return nil
}

func (s *scenarioState) thereShouldBeARuleProblem(configMap, key, mentioning string) error {
	_, problems := s.activeRules()
	for _, p := range problems {
		if p.ConfigMap == configMap && p.Key == key && strings.Contains(p.Error, mentioning) {
			return nil
		}
	}
	return fmt.Errorf("no rule problem for %s key %s mentioning %q; problems: %+v", configMap, key, mentioning, problems)
}

func (s *scenarioState) thereShouldBeNoRuleProblems() error {
	if _, problems := s.activeRules(); len(problems) != 0 {
		return fmt.Errorf("expected no rule problems, got %+v", problems)
	}
	return nil
}

func (s *scenarioState) theRulesShouldHaveChanged(times int) error {
	if s.ruleChanges != times {
		return fmt.Errorf("rules changed %d times, want %d", s.ruleChanges, times)
	}
	return nil
}

func (s *scenarioState) theExceptionsConfigMapSelectorIs(selector string) error {
	sel, err := labels.Parse(selector)
	if err != nil {
		return err
	}
	s.excSelector = sel
	return nil
}

func (s *scenarioState) theConfigMapHasLabel(name, namespace, key, value string) error {
	cm, ok := s.pendingConfigMaps[types.NamespacedName{Namespace: namespace, Name: name}]
	if !ok {
		return fmt.Errorf("no pending ConfigMap %s/%s", namespace, name)
	}
	if cm.Labels == nil {
		cm.Labels = map[string]string{}
	}
	cm.Labels[key] = value
	return nil
}

func ruleProblemsFromTable(table *godog.Table) []RuleProblem {
	col := map[string]int{}
	for i, c := range table.Rows[0].Cells {
		col[c.Value] = i
	}
	var problems []RuleProblem
	for _, row := range table.Rows[1:] {
		var p RuleProblem
		for field, idx := range col {
			val := row.Cells[idx].Value
			switch field {
			case "configMap":
				p.ConfigMap = val
			case "key":
				p.Key = val
			case "ruleId":
				p.RuleID = val
			case "error":
				p.Error = val
			}
		}
		problems = append(problems, p)
	}
	return problems
}

func (s *scenarioState) theControllerHasTheseRuleProblems(table *godog.Table) error {
	return s.theControllerHasActiveRulesAndProblems(0, table)
}

func (s *scenarioState) theControllerHasActiveRulesAndProblems(active int, table *godog.Table) error {
	s.ruleStatus = &RuleStatus{}
	s.ruleStatus.Set(active, ruleProblemsFromTable(table))
	return nil
}

func (s *scenarioState) theResponseShouldHaveRuleErrors(count int) error {
	if len(s.resp.RuleErrors) != count {
		return fmt.Errorf("ruleErrors = %+v, want %d", s.resp.RuleErrors, count)
	}
	return nil
}

func (s *scenarioState) ruleErrorShouldBeFor(index int, configMap, key string) error {
	if index < 1 || index > len(s.resp.RuleErrors) {
		return fmt.Errorf("no rule error %d, only have %d", index, len(s.resp.RuleErrors))
	}
	p := s.resp.RuleErrors[index-1]
	if p.ConfigMap != configMap || p.Key != key {
		return fmt.Errorf("rule error %d = %+v, want ConfigMap %s key %s", index, p, configMap, key)
	}
	return nil
}

func (s *scenarioState) theResponseBodyShouldNotContain(text string) error {
	if strings.Contains(s.rec.Body.String(), text) {
		return fmt.Errorf("response body contains %q:\n%s", text, s.rec.Body.String())
	}
	return nil
}
