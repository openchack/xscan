package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/cucumber/godog"
	xscan "github.com/openchack/xscan"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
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

	pendingConfigMap *corev1.ConfigMap
	reconciled       []xscan.Exception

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

	ctx.When(`^metrics are collected with exceptions-affect-score (true|false)$`, s.metricsAreCollectedWith)
	ctx.Then(`^metric "([^"]*)" should be (\d+)$`, s.metricShouldBe)
	ctx.Then(`^metric "([^"]*)" with severity "([^"]*)" should be (\d+)$`, s.metricWithSeverityShouldBe)
	ctx.Then(`^metric "([^"]*)" with severity "([^"]*)" should not be reported$`, s.metricWithSeverityShouldNotBeReported)
}

// exceptionFieldsFromTable builds one xscan.Exception per data row, reading
// column values by header name (ruleId/namespace/name/reason/link/expires)
// so the same helper works whether a scenario's table lists every field or
// just the ones it cares about.
func exceptionFieldsFromTable(table *godog.Table) []xscan.Exception {
	col := map[string]int{}
	for i, c := range table.Rows[0].Cells {
		col[c.Value] = i
	}

	var exceptions []xscan.Exception
	for _, row := range table.Rows[1:] {
		var e xscan.Exception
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

	var violations []xscan.Violation
	for _, row := range table.Rows[1:] {
		var v xscan.Violation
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

	var got []xscan.Exception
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
	violationsHandler(s.store, s.excStore, affectScore).ServeHTTP(rec, req)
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
func (s *scenarioState) violationAt(index int) (*xscan.Violation, error) {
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

// aConfigMapWithKey builds up one pending ConfigMap across one or more Given
// steps (a scenario may list several keys on the same ConfigMap, e.g. one
// good and one malformed), to be reconciled against a fake client by
// iReconcileTheConfigMap.
func (s *scenarioState) aConfigMapWithKey(name, namespace, key, value string) error {
	if s.pendingConfigMap == nil || s.pendingConfigMap.Name != name || s.pendingConfigMap.Namespace != namespace {
		s.pendingConfigMap = &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Data:       map[string]string{},
		}
	}
	s.pendingConfigMap.Data[key] = value
	return nil
}

// iReconcileTheConfigMap runs an ExceptionsReconciler.Reconcile directly
// against a fake client (no real API server needed — ExceptionsReconciler
// has no namespace-object or discovery dependency). Omitting the Given step
// entirely (so no ConfigMap exists) exercises the "ConfigMap deleted"
// reconcile path.
func (s *scenarioState) iReconcileTheConfigMap(name, namespace string) error {
	builder := fake.NewClientBuilder().WithScheme(scheme.Scheme)
	if s.pendingConfigMap != nil {
		builder = builder.WithObjects(s.pendingConfigMap)
	}
	c := builder.Build()

	var captured []xscan.Exception
	seen := false
	reconciler := &ExceptionsReconciler{
		Client: c,
		OnResult: func(_ types.NamespacedName, exceptions []xscan.Exception) {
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
