package app

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/sdk/resource"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"golang.org/x/net/http/httpguts"

	"github.com/mutex-solutions/cadenza/internal/pkg/sqlwatch"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

type traceConfig struct{ endpoint, headers, service, sampler, arg string }

func traceSettings(get func(string) string) traceConfig {
	return traceConfig{get("OTEL_EXPORTER_OTLP_ENDPOINT"), get("OTEL_EXPORTER_OTLP_HEADERS"), get("OTEL_SERVICE_NAME"), get("OTEL_TRACES_SAMPLER"), get("OTEL_TRACES_SAMPLER_ARG")}
}

// WithSpanExporter records local audits without a collector.
func WithSpanExporter(e sdk.SpanExporter) Option { return func(o *options) { o.exporter = e } }

func (c traceConfig) sampling(log *slog.Logger) (sdk.Sampler, error) {
	name, parent := strings.CutPrefix(c.sampler, "parentbased_")
	var sampler sdk.Sampler
	switch name {
	case "always_on":
		sampler = sdk.AlwaysSample()
	case "always_off":
		sampler = sdk.NeverSample()
	case "traceidratio":
		ratio, err := strconv.ParseFloat(c.arg, 64)
		if c.arg == "" {
			ratio, err = 1, nil
		}
		if err != nil || math.IsNaN(ratio) || ratio < 0 || ratio > 1 {
			return nil, errors.New("OTEL_TRACES_SAMPLER_ARG must be a ratio between 0 and 1")
		}
		sampler = sdk.TraceIDRatioBased(ratio)
	default:
		log.Warn("unknown OTEL_TRACES_SAMPLER; using parentbased_always_on")
		return sdk.ParentBased(sdk.AlwaysSample()), nil
	}
	if parent {
		sampler = sdk.ParentBased(sampler)
	}
	return sampler, nil
}

func (c traceConfig) exporter(log *slog.Logger) (*otlp, error) {
	u, err := url.Parse(c.endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("OTEL_EXPORTER_OTLP_ENDPOINT must be an HTTP or HTTPS base URL")
	}
	h := http.Header{}
	if c.headers != "" {
		for part := range strings.SplitSeq(c.headers, ",") {
			name, val, ok := strings.Cut(part, "=")
			name = strings.TrimSpace(name)
			value, err := url.PathUnescape(strings.TrimSpace(val))
			if !ok || err != nil || !httpguts.ValidHeaderFieldName(name) || !httpguts.ValidHeaderFieldValue(value) {
				return nil, errors.New("invalid OTEL_EXPORTER_OTLP_HEADERS")
			}
			h.Set(name, value)
		}
	}
	h.Set("Content-Type", "application/x-protobuf")
	return &otlp{log: log, service: c.service, url: u.JoinPath("v1/traces").String(), headers: h}, nil
}

// No global provider, environment resource detector or fallback collector.
func (o *options) monitor(cfg Config, log *slog.Logger) (*tracework.Monitor, *sdk.TracerProvider, error) {
	if cfg.traces.endpoint == "" && o.exporter == nil && cfg.MetricsToken == "" {
		return nil, nil, nil
	}
	var m tracework.Monitor
	var provider *sdk.TracerProvider
	if cfg.traces.endpoint != "" || o.exporter != nil {
		sampler, err := cfg.traces.sampling(log)
		if err != nil {
			return nil, nil, err
		}
		var processor sdk.TracerProviderOption
		if o.exporter != nil {
			processor = sdk.WithSyncer(o.exporter)
		} else {
			e, err := cfg.traces.exporter(log)
			if err != nil {
				return nil, nil, err
			}
			processor = sdk.WithBatcher(e, sdk.WithBatchTimeout(time.Second))
		}
		provider = sdk.NewTracerProvider(sdk.WithResource(resource.Empty()), sdk.WithSampler(sampler), processor)
		m.Tracer = provider.Tracer("cadenza")
	}
	watch := &sqlwatch.Watch{Observe: tracework.SQL}
	if o.wrapDriver == nil {
		o.wrapDriver = watch.Wrap
	}
	return &m, provider, nil
}

func stopTraces(parent context.Context, p *sdk.TracerProvider) error {
	if p == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 4*time.Second)
	defer cancel()
	return p.Shutdown(ctx)
}
