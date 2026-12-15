package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/theopenconversationkit/tock-mcp-server/config"
)

func TestSetup_Disabled(t *testing.T) {
	providers, err := Setup(context.Background(), config.TelemetryConfig{Enabled: false})
	if err != nil {
		t.Fatalf("Setup() error: %v", err)
	}
	if err := providers.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() error: %v", err)
	}
}

func TestSetup_ExportsTracesAndMetrics(t *testing.T) {
	var mu sync.Mutex
	paths := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths[r.URL.Path] = true
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	providers, err := Setup(context.Background(), config.TelemetryConfig{
		Enabled:     true,
		ServiceName: "test-service",
		Endpoint:    srv.URL,
		Insecure:    true,
		SampleRatio: 1.0,
	})
	if err != nil {
		t.Fatalf("Setup() error: %v", err)
	}

	ctx := context.Background()
	_, span := otel.Tracer("test").Start(ctx, "test-span")
	span.End()

	counter, err := otel.Meter("test").Int64Counter("test.counter")
	if err != nil {
		t.Fatalf("Int64Counter() error: %v", err)
	}
	counter.Add(ctx, 1, metric.WithAttributes(attribute.String("key", "value")))

	shutdownCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := providers.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown() error: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if !paths["/v1/traces"] {
		t.Fatalf("expected traces to be exported to /v1/traces, got %v", paths)
	}
	if !paths["/v1/metrics"] {
		t.Fatalf("expected metrics to be exported to /v1/metrics, got %v", paths)
	}
}
