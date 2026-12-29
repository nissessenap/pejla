// Package telemetry sends traces and metrics from pejla serve to the collector that its owner has set, with OpenTelemetry.
// Nothing else in pejla starts it.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/go-logr/logr"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"

	"github.com/NissesSenap/pejla/internal/version"
)

// Settings says what to send. Where to, and everything else, OpenTelemetry's own code reads from the environment.
type Settings struct{ Traces, Metrics bool }

// Read follows OpenTelemetry's standard variables, except that nothing is sent unless one of them asks for it.
func Read(getenv func(string) string) (Settings, error) {
	if strings.EqualFold(getenv("OTEL_SDK_DISABLED"), "true") {
		return Settings{}, nil
	}
	traces, tracesErr := wanted(getenv, "TRACES")
	metrics, metricsErr := wanted(getenv, "METRICS")
	return Settings{traces, metrics}, errors.Join(tracesErr, metricsErr)
}

func wanted(getenv func(string) string, signal string) (bool, error) {
	exporter := "OTEL_" + signal + "_EXPORTER"
	chosen := strings.ToLower(getenv(exporter))
	switch chosen {
	case "", "otlp":
	case "none":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be otlp or none, and is %q", exporter, chosen)
	}
	endpoint, address := either(getenv, signal, "ENDPOINT")
	if address == "" && chosen == "" {
		return false, nil
	}
	// With a mistake in one of these two, OpenTelemetry would send to somewhere else, or in another way.
	if address == "" {
		address = "http://localhost:4318" // as OpenTelemetry does
	}
	if u, err := url.Parse(address); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return false, fmt.Errorf("%s must be an address such as http://localhost:4318", endpoint) // without it, as it can have a password
	}
	if name, protocol := either(getenv, signal, "PROTOCOL"); protocol != "" && protocol != "http/protobuf" {
		return false, fmt.Errorf("%s must be http/protobuf, and is %q", name, protocol)
	}
	return true, nil
}

// either gives the variable for only this signal if it's set, and otherwise the one for all.
func either(getenv func(string) string, signal, setting string) (name, value string) {
	name = "OTEL_EXPORTER_OTLP_" + signal + "_" + setting
	if value = getenv(name); value == "" {
		name = "OTEL_EXPORTER_OTLP_" + setting
		value = getenv(name)
	}
	return name, value
}

// Start makes everything that uses OpenTelemetry send. stop sends what is left. A collector that doesn't answer is only a line
// in the log.
func Start(ctx context.Context, s Settings, log *slog.Logger) (stop func(context.Context), err error) {
	otel.SetLogger(logr.FromSlogHandler(log.Handler()))
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { log.Warn("problem with traces or metrics", "error", err) }))
	about, err := resource.New(ctx, resource.WithTelemetrySDK(),
		resource.WithAttributes(semconv.ServiceName("pejla"), semconv.ServiceVersion(version.String())),
		resource.WithFromEnv()) // last, so that OTEL_SERVICE_NAME wins
	if err != nil {
		return nil, err
	}
	var stops []func(context.Context) error
	if s.Traces {
		exporter, err := otlptracehttp.New(ctx)
		if err != nil {
			return nil, err
		}
		traces := trace.NewTracerProvider(trace.WithResource(about), trace.WithBatcher(withoutReader{exporter}))
		otel.SetTracerProvider(traces)
		stops = append(stops, traces.Shutdown)
	}
	if s.Metrics {
		exporter, err := otlpmetrichttp.New(ctx)
		if err != nil {
			return nil, err
		}
		metrics := metric.NewMeterProvider(metric.WithResource(about), metric.WithReader(metric.NewPeriodicReader(exporter)), metric.WithView(withoutHost))
		otel.SetMeterProvider(metrics)
		stops = append(stops, metrics.Shutdown)
		if err := runtime.Start(); err != nil {
			return nil, err
		}
	}
	return func(ctx context.Context) {
		for _, stop := range stops {
			if err := stop(ctx); err != nil {
				otel.Handle(err)
			}
		}
	}, nil
}

// withoutHost is because anyone can send any Host header, and each new one would be a new series.
var withoutHost = metric.NewView(metric.Instrument{Name: "http.server.*"},
	metric.Stream{AttributeFilter: attribute.NewDenyKeysFilter(semconv.ServerAddressKey, semconv.ServerPortKey)})

// readerKeys say who looked at a page, or at which file, which pejla promises not to store.
var readerKeys = attribute.NewDenyKeysFilter(semconv.ClientAddressKey, semconv.NetworkPeerAddressKey, semconv.NetworkPeerPortKey,
	semconv.UserAgentOriginalKey, semconv.URLQueryKey)

type withoutReader struct{ trace.SpanExporter }

func (w withoutReader) ExportSpans(ctx context.Context, spans []trace.ReadOnlySpan) error {
	kept := make([]trace.ReadOnlySpan, len(spans))
	for i, span := range spans {
		kept[i] = anonymous{span}
	}
	return w.SpanExporter.ExportSpans(ctx, kept)
}

type anonymous struct{ trace.ReadOnlySpan }

func (a anonymous) Attributes() []attribute.KeyValue {
	var kept []attribute.KeyValue
	for _, one := range a.ReadOnlySpan.Attributes() {
		if readerKeys(one) {
			kept = append(kept, one)
		}
	}
	return kept
}
