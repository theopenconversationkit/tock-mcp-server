package config

import (
	"strings"
	"testing"
)

func TestServerConfig_ToolDescriptionFields(t *testing.T) {
	cfg, err := Load("../tests/config.tock-rag.yaml")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	// Vérifier tool_name
	if cfg.Server.ToolName != "ask_tock_rag" {
		t.Fatalf("expected ToolName='ask_tock_rag', got %q", cfg.Server.ToolName)
	}

	// Vérifier tool_description (doit contenir du texte spécifique)
	if !strings.Contains(cfg.Server.ToolDescription, "RAG") {
		t.Fatalf("expected ToolDescription to contain 'RAG', got %q", cfg.Server.ToolDescription)
	}

	// Vérifier input_question_description
	if cfg.Server.InputQuestionDescription == "" {
		t.Fatalf("expected InputQuestionDescription to be non-empty")
	}
	if !strings.Contains(cfg.Server.InputQuestionDescription, "Question technique") {
		t.Fatalf("expected InputQuestionDescription to contain 'Question technique', got %q", cfg.Server.InputQuestionDescription)
	}
}

func TestServerConfig_DebugFromEnv(t *testing.T) {
	t.Setenv("TOCK_MCP_SERVER_DEBUG", "true")

	cfg, err := Load("../config.yaml")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if !cfg.Server.Debug {
		t.Fatalf("expected Server.Debug=true from environment, got false")
	}
}

func TestTelemetryConfig_DefaultsAndStandardEnv(t *testing.T) {
	cfg, err := Load("../config.yaml")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Telemetry.Enabled {
		t.Fatalf("expected telemetry disabled by default")
	}
	if cfg.Telemetry.Endpoint != "http://localhost:4318" {
		t.Fatalf("expected default endpoint, got %q", cfg.Telemetry.Endpoint)
	}

	t.Setenv("OTEL_SERVICE_NAME", "env-service")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://collector:4318")
	cfg, err = Load("../config.yaml")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Telemetry.ServiceName != "env-service" {
		t.Fatalf("expected OTEL_SERVICE_NAME override, got %q", cfg.Telemetry.ServiceName)
	}
	if cfg.Telemetry.Endpoint != "http://collector:4318" {
		t.Fatalf("expected OTEL_EXPORTER_OTLP_ENDPOINT override, got %q", cfg.Telemetry.Endpoint)
	}

	t.Setenv("TOCK_MCP_TELEMETRY_ENABLED", "true")
	t.Setenv("OTEL_SDK_DISABLED", "true")
	cfg, err = Load("../config.yaml")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Telemetry.Enabled {
		t.Fatalf("expected OTEL_SDK_DISABLED=true to disable telemetry")
	}
}
