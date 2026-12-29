package telemetry

import (
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	const all, collector = "OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318"
	for name, c := range map[string]struct {
		env  []string
		want Settings
		err  string
	}{
		"off":                {nil, Settings{}, ""},
		"both":               {[]string{all, collector}, Settings{true, true}, ""},
		"both, disabled":     {[]string{all, collector, "OTEL_SDK_DISABLED", "True"}, Settings{}, ""},
		"only traces":        {[]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", collector}, Settings{Traces: true}, ""},
		"no traces":          {[]string{all, collector, "OTEL_TRACES_EXPORTER", "none"}, Settings{Metrics: true}, ""},
		"by exporter":        {[]string{"OTEL_METRICS_EXPORTER", "otlp"}, Settings{Metrics: true}, ""},
		"other settings":     {[]string{"OTEL_SERVICE_NAME", "x", "OTEL_EXPORTER_OTLP_PROTOCOL", "grpc"}, Settings{}, ""},
		"known protocol":     {[]string{all, collector, "OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf"}, Settings{true, true}, ""},
		"Prometheus":         {[]string{"OTEL_METRICS_EXPORTER", "prometheus"}, Settings{}, "OTEL_METRICS_EXPORTER must be otlp or none"},
		"grpc":               {[]string{all, collector, "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "grpc"}, Settings{Metrics: true}, "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL must be"},
		"grpc, by exporter":  {[]string{"OTEL_TRACES_EXPORTER", "otlp", "OTEL_EXPORTER_OTLP_PROTOCOL", "grpc"}, Settings{}, "OTEL_EXPORTER_OTLP_PROTOCOL must be"},
		"password":           {[]string{all, "http://me:hidden@localhost:4318"}, Settings{}, all + " can't have a user or password"},
		"address of no kind": {[]string{all, "me:hidden@localhost:4318"}, Settings{}, all + " must be an address"},
	} {
		t.Run(name, func(t *testing.T) {
			env := map[string]string{}
			for i := 0; i < len(c.env); i += 2 {
				env[c.env[i]] = c.env[i+1]
			}
			got, err := Read(func(name string) string { return env[name] })
			if got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
			if (err != nil) != (c.err != "") || err != nil && (!strings.Contains(err.Error(), c.err) || strings.Contains(err.Error(), "hidden")) {
				t.Errorf("got %v, want %q", err, c.err)
			}
		})
	}
}
