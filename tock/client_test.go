package tock

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/theopenconversationkit/tock-mcp-server/config"
)

func TestAsk_HeaderOverrideIsCaseInsensitive(t *testing.T) {
	var gotFilter string
	var gotUserID string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotFilter = r.Header.Get("X-Toki-Filter")
		var q Query
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Errorf("decode request: %v", err)
		}
		gotUserID = q.UserID
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"responses":[{"text":"ok"}]}`))
	}))
	defer ts.Close()

	client := NewClient(config.TockConfig{
		BaseURL:   ts.URL,
		Namespace: "app",
		Bot:       "bot",
		Connector: "web",
		UserID:    "u1",
		ExtraHeaders: map[string]string{
			"x-toki-filter": "",
		},
	}, false)

	_, err := client.Ask(context.Background(), "hello", "u1-conv1", map[string]string{
		"X-Toki-Filter": "category:faq",
	})
	if err != nil {
		t.Fatalf("Ask() error: %v", err)
	}

	if gotFilter != "category:faq" {
		t.Fatalf("expected X-Toki-Filter override to be applied, got %q", gotFilter)
	}
	if gotUserID != "u1-conv1" {
		t.Fatalf("expected user_id %q, got %q", "u1-conv1", gotUserID)
	}
}

func TestAsk_UserIDFallsBackToConfig(t *testing.T) {
	var gotUserID string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q Query
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Errorf("decode request: %v", err)
		}
		gotUserID = q.UserID
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"responses":[{"text":"ok"}]}`))
	}))
	defer ts.Close()

	client := NewClient(config.TockConfig{
		BaseURL:   ts.URL,
		Namespace: "app",
		Bot:       "bot",
		Connector: "web",
		UserID:    "legacy-user",
	}, false)

	_, err := client.Ask(context.Background(), "hello", "", nil)
	if err != nil {
		t.Fatalf("Ask() error: %v", err)
	}

	if gotUserID != "legacy-user" {
		t.Fatalf("expected fallback user_id %q, got %q", "legacy-user", gotUserID)
	}
}

func TestAsk_PropagatesTraceParent(t *testing.T) {
	var gotTraceparent string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTraceparent = r.Header.Get("traceparent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"responses":[{"text":"ok"}]}`))
	}))
	defer ts.Close()

	oldProvider := otel.GetTracerProvider()
	oldPropagator := otel.GetTextMapPropagator()
	tp := sdktrace.NewTracerProvider()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	defer func() {
		_ = tp.Shutdown(context.Background())
		otel.SetTracerProvider(oldProvider)
		otel.SetTextMapPropagator(oldPropagator)
	}()

	ctx, span := tp.Tracer("test").Start(context.Background(), "parent")
	defer span.End()

	client := NewClient(config.TockConfig{
		BaseURL:   ts.URL,
		Namespace: "app",
		Bot:       "bot",
		Connector: "web",
	}, false)

	if _, err := client.Ask(ctx, "hello", "u1-conv1", nil); err != nil {
		t.Fatalf("Ask() error: %v", err)
	}

	traceID := span.SpanContext().TraceID().String()
	if !strings.Contains(gotTraceparent, traceID) {
		t.Fatalf("expected traceparent to contain trace ID %q, got %q", traceID, gotTraceparent)
	}
}

func TestAsk_DebugLogsHTTPExchange(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"responses":[{"text":"debug-response"}]}`))
	}))
	defer ts.Close()

	var buf bytes.Buffer
	oldWriter := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(oldWriter)

	client := NewClient(config.TockConfig{
		BaseURL:   ts.URL,
		Namespace: "app",
		Bot:       "bot",
		Connector: "web",
	}, true)

	_, err := client.Ask(context.Background(), "debug-question", "u1-conv1", nil)
	if err != nil {
		t.Fatalf("Ask() error: %v", err)
	}

	logs := buf.String()
	for _, want := range []string{"[tock-client] request:", "debug-question", "[tock-client] response: status=200", "debug-response"} {
		if !strings.Contains(logs, want) {
			t.Fatalf("expected debug logs to contain %q, got: %s", want, logs)
		}
	}
}

func TestAsk_NoDebugLogsWhenDisabled(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"responses":[{"text":"quiet-response"}]}`))
	}))
	defer ts.Close()

	var buf bytes.Buffer
	oldWriter := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(oldWriter)

	client := NewClient(config.TockConfig{
		BaseURL:   ts.URL,
		Namespace: "app",
		Bot:       "bot",
		Connector: "web",
	}, false)

	_, err := client.Ask(context.Background(), "quiet-question", "u1-conv1", nil)
	if err != nil {
		t.Fatalf("Ask() error: %v", err)
	}

	if logs := buf.String(); logs != "" {
		t.Fatalf("expected no logs when debug is disabled, got: %s", logs)
	}
}
