package main

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric/noop"
)

// TestNewMeterProviderDisabledByDefault proves the "no endpoint configured"
// path is genuinely a no-op: no OTLP exporter or periodic reader is ever
// constructed, so there's no exporter goroutine and no possibility of
// network I/O. It's the thing this whole feature is supposed to guarantee —
// checked here, not just asserted in a comment.
//
// This is deliberately a plain Go test, not Gherkin — it's SDK-construction
// plumbing (did an exporter/reader get built at all), not the metric
// *values* a running Controller reports, which is the business-rule-shaped
// behavior covered by features/metrics.feature instead.
func TestNewMeterProviderDisabledByDefault(t *testing.T) {
	provider, shutdown, err := newMeterProvider(context.Background(), "", 0)
	if err != nil {
		t.Fatalf("newMeterProvider(\"\"): unexpected error: %v", err)
	}

	if _, ok := provider.(noop.MeterProvider); !ok {
		t.Fatalf("newMeterProvider(\"\") = %T, want noop.MeterProvider (no exporter/reader should be constructed when -otel-endpoint is empty)", provider)
	}

	// The no-op shutdown must also be harmless to call, exactly as a real
	// one would be during the controller's normal shutdown path.
	if err := shutdown(context.Background()); err != nil {
		t.Errorf("no-op shutdown returned an error: %v", err)
	}
}

// attributesMatch reports whether set is exactly want (nil/empty means no
// attributes) — shared with features_test.go's metric-assertion steps, since
// the metric *values* this feature reports are covered there, in Gherkin
// (see features/metrics.feature), not duplicated here.
func attributesMatch(set attribute.Set, want map[string]string) bool {
	if set.Len() != len(want) {
		return false
	}
	for k, v := range want {
		got, ok := set.Value(attribute.Key(k))
		if !ok || got.AsString() != v {
			return false
		}
	}
	return true
}
