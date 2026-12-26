package main

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

// newMeterProvider builds the metric.MeterProvider the controller reports
// its metrics through, plus a shutdown func that must be called (with a
// bounded context) before the process exits so any buffered export is
// flushed rather than dropped.
//
// When endpoint is empty, this constructs nothing: no exporter, no reader,
// no background goroutine, no network I/O — just the OTel SDK's no-op
// MeterProvider, whose instruments are all inert. This is deliberate and
// load-bearing: xscan is a security tool, and it must never dial out on its
// own. The OTel Go SDK's own default behavior, if left unconfigured, is to
// assume a Collector at localhost:4318 and try to export there anyway —
// exactly the kind of silent phone-home behavior this project has
// specifically chosen to avoid. Metrics are opt-in, enabled only by an
// operator explicitly setting -otel-endpoint to a Collector *they* run.
func newMeterProvider(ctx context.Context, endpoint string, interval time.Duration) (metric.MeterProvider, func(context.Context) error, error) {
	if endpoint == "" {
		return noop.NewMeterProvider(), func(context.Context) error { return nil }, nil
	}

	exporter, err := otlpmetrichttp.New(ctx,
		otlpmetrichttp.WithEndpoint(endpoint),
		// WithInsecure: -otel-endpoint is documented as a bare host:port,
		// with no scheme, so there's no way for an operator to opt into TLS
		// through the flag as it stands today. Assuming plaintext here
		// (rather than defaulting to TLS against a bare host:port, which
		// would just fail to connect) keeps the documented contract
		// truthful. Supporting TLS (e.g. a -otel-insecure=false flag, or
		// accepting a full URL) is a reasonable future improvement, just
		// not implemented yet.
		otlpmetrichttp.WithInsecure(), // #nosec G402 -- see comment above: plaintext matches the documented host:port contract of -otel-endpoint; TLS support is a documented future improvement, not an oversight.
	)
	if err != nil {
		return nil, nil, fmt.Errorf("creating OTLP metric exporter: %w", err)
	}

	reader := sdkmetric.NewPeriodicReader(exporter, sdkmetric.WithInterval(interval))
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	return provider, provider.Shutdown, nil
}

// registerViolationMetrics registers the controller's observable gauges
// against meter. Each callback calls buildReport fresh on every collection,
// so reported values always reflect the Store/ExceptionStore's current
// state rather than a value cached at registration time. exceptions may be
// nil (the exceptions feature disabled), matching buildReport's own
// contract.
//
// When meter comes from the no-op MeterProvider (see newMeterProvider),
// registration itself is a harmless no-op: the returned instruments collect
// nothing and the callbacks below are simply never invoked. This is why
// main.go calls this unconditionally rather than special-casing "metrics
// disabled" — the no-op provider already makes it inert.
func registerViolationMetrics(meter metric.Meter, store *Store, exceptions *ExceptionStore, affectScore bool) error {
	scoreGauge, err := meter.Int64ObservableGauge(
		"xscan.score",
		metric.WithDescription("Current /violations report score (0-100)."),
	)
	if err != nil {
		return fmt.Errorf("registering xscan.score: %w", err)
	}

	violationsGauge, err := meter.Int64ObservableGauge(
		"xscan.violations",
		metric.WithDescription("Current violation count by severity, regardless of acknowledgment."),
	)
	if err != nil {
		return fmt.Errorf("registering xscan.violations: %w", err)
	}

	ackedViolationsGauge, err := meter.Int64ObservableGauge(
		"xscan.violations.acknowledged",
		metric.WithDescription("Current acknowledged (exception-matched) violation count by severity."),
	)
	if err != nil {
		return fmt.Errorf("registering xscan.violations.acknowledged: %w", err)
	}

	exceptionsGauge, err := meter.Int64ObservableGauge(
		"xscan.exceptions",
		metric.WithDescription("Current number of loaded exceptions, merged across every exceptions ConfigMap."),
	)
	if err != nil {
		return fmt.Errorf("registering xscan.exceptions: %w", err)
	}

	watchedObjectsGauge, err := meter.Int64ObservableGauge(
		"xscan.watched_objects",
		metric.WithDescription("Current number of watched objects with at least one violation."),
	)
	if err != nil {
		return fmt.Errorf("registering xscan.watched_objects: %w", err)
	}

	_, err = meter.RegisterCallback(
		func(_ context.Context, o metric.Observer) error {
			score, results := buildReport(store, exceptions, affectScore, time.Now())

			o.ObserveInt64(scoreGauge, int64(score))

			bySeverity := map[string]int64{}
			ackedBySeverity := map[string]int64{}
			for _, r := range results {
				for _, v := range r.Violations {
					bySeverity[v.Severity]++
					if v.Acknowledged {
						ackedBySeverity[v.Severity]++
					}
				}
			}
			for severity, count := range bySeverity {
				o.ObserveInt64(violationsGauge, count, metric.WithAttributes(attribute.String("severity", severity)))
			}
			for severity, count := range ackedBySeverity {
				o.ObserveInt64(ackedViolationsGauge, count, metric.WithAttributes(attribute.String("severity", severity)))
			}

			var exceptionCount int64
			if exceptions != nil {
				exceptionCount = int64(len(exceptions.All()))
			}
			o.ObserveInt64(exceptionsGauge, exceptionCount)

			o.ObserveInt64(watchedObjectsGauge, int64(len(results)))

			return nil
		},
		scoreGauge, violationsGauge, ackedViolationsGauge, exceptionsGauge, watchedObjectsGauge,
	)
	if err != nil {
		return fmt.Errorf("registering violation metrics callback: %w", err)
	}
	return nil
}

// registerRuleMetrics registers the gauges describing the rule set itself:
// how many rules are active and how many custom rules couldn't be loaded
// or watched for. status may be nil, which reports zero for both.
func registerRuleMetrics(meter metric.Meter, status *RuleStatus) error {
	rulesGauge, err := meter.Int64ObservableGauge(
		"xscan.rules",
		metric.WithDescription("Number of rules currently active, built-in and custom."),
	)
	if err != nil {
		return fmt.Errorf("registering xscan.rules: %w", err)
	}
	errorsGauge, err := meter.Int64ObservableGauge(
		"xscan.rules.errors",
		metric.WithDescription("Number of problems loading custom rules from ConfigMaps or watching the kinds they target."),
	)
	if err != nil {
		return fmt.Errorf("registering xscan.rules.errors: %w", err)
	}

	_, err = meter.RegisterCallback(
		func(_ context.Context, o metric.Observer) error {
			active, problems := status.Get()
			o.ObserveInt64(rulesGauge, int64(active))
			o.ObserveInt64(errorsGauge, int64(len(problems)))
			return nil
		},
		rulesGauge, errorsGauge,
	)
	if err != nil {
		return fmt.Errorf("registering rule metrics callback: %w", err)
	}
	return nil
}
