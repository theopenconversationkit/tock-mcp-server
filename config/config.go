package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// TockConfig holds the connection parameters for the Tock web-connector API.
type TockConfig struct {
	BaseURL      string            `mapstructure:"base_url"`       // Base URL of the Tock instance, without trailing slash.
	Namespace    string            `mapstructure:"namespace"`      // Tock namespace (usually the organisation name).
	Bot          string            `mapstructure:"bot"`            // Bot identifier within the namespace.
	Connector    string            `mapstructure:"connector"`      // Web-connector identifier exposed by the bot.
	UserID       string            `mapstructure:"user_id"`        // Legacy fixed user ID, also used as the prefix when PrefixUserID is empty.
	PrefixUserID string            `mapstructure:"prefix_user_id"` // Prefix for the per-conversation user ID sent to Tock.
	ExtraHeaders map[string]string `mapstructure:"extra_headers"`  // Optional HTTP headers forwarded to Tock (name → default value; empty string means no default).
	Timeout      time.Duration     `mapstructure:"timeout"`        // Max time to wait for a Tock API response. Default: 25s.
}

// ResolveUserID builds the Tock user ID for a conversation.
// The user ID is "<prefix>-<conversationID>".
// The prefix is PrefixUserID when set, otherwise UserID (backward compatibility).
// If the prefix is empty, the conversation ID alone is returned.
func (c TockConfig) ResolveUserID(conversationID string) string {
	prefix := strings.TrimSpace(c.PrefixUserID)
	if prefix == "" {
		prefix = strings.TrimSpace(c.UserID)
	}
	switch {
	case prefix == "":
		return conversationID
	case conversationID == "":
		return prefix
	default:
		return prefix + "-" + conversationID
	}
}

// ServerConfig holds the HTTP server parameters.
type ServerConfig struct {
	Addr                     string        `mapstructure:"addr"`                       // Listen address, e.g. ":8083".
	ToolName                 string        `mapstructure:"tool_name"`                  // Name of the MCP tool exposed to AI clients. Defaults to "ask_tock" if empty.
	ToolDescription          string        `mapstructure:"tool_description"`           // Description of the MCP tool shown to AI clients. Falls back to a built-in default if empty.
	InputQuestionDescription string        `mapstructure:"input_question_description"` // Description of the "question" input parameter. Falls back to a built-in default if empty.
	ReadHeaderTimeout        time.Duration `mapstructure:"read_header_timeout"`        // Max time to read request headers. Default: 5s.
	ReadTimeout              time.Duration `mapstructure:"read_timeout"`               // Max time to read the full request. Default: 15s.
	WriteTimeout             time.Duration `mapstructure:"write_timeout"`              // Max time to write the response. Default: 30s.
	IdleTimeout              time.Duration `mapstructure:"idle_timeout"`               // Max keep-alive idle time. Default: 60s.
	ShutdownTimeout          time.Duration `mapstructure:"shutdown_timeout"`           // Graceful shutdown deadline. Default: 10s.
	Debug                    bool          `mapstructure:"debug"`                      // Enable verbose debug logs (tool questions/answers and Tock HTTP exchanges). Default: false.
}

// OAuthConfig holds the OAuth 2.1 Resource Server parameters.
// When Enabled is true, the server validates incoming Bearer tokens on protected endpoints.
type OAuthConfig struct {
	Enabled        bool     `mapstructure:"enabled"`         // Enable OAuth 2.1 token validation.
	Issuer         string   `mapstructure:"issuer"`          // Expected token issuer (iss claim). Also used for OIDC Discovery if JwksURL is empty.
	JwksURL        string   `mapstructure:"jwks_url"`        // Explicit JWKS endpoint URL. If empty, derived from Issuer via OIDC Discovery.
	Audience       string   `mapstructure:"audience"`        // Expected audience (aud claim). Leave empty to skip audience check.
	RequiredScopes []string `mapstructure:"required_scopes"` // Scopes that must be present in the token's "scope" claim.
}

// TelemetryConfig holds the OpenTelemetry OTLP/HTTP export parameters.
type TelemetryConfig struct {
	Enabled     bool    `mapstructure:"enabled"`      // Enable OpenTelemetry traces and metrics. Default: false.
	ServiceName string  `mapstructure:"service_name"` // service.name resource attribute.
	Endpoint    string  `mapstructure:"endpoint"`     // OTLP/HTTP collector endpoint URL, e.g. "http://localhost:4318".
	Insecure    bool    `mapstructure:"insecure"`     // Disable TLS for the OTLP exporter. Default: true.
	SampleRatio float64 `mapstructure:"sample_ratio"` // Trace sampling ratio between 0 and 1. Default: 1.0.
}

// Config is the top-level configuration structure loaded using Viper.
type Config struct {
	Tock      TockConfig      `mapstructure:"tock"`
	Server    ServerConfig    `mapstructure:"server"`
	OAuth     OAuthConfig     `mapstructure:"oauth"`
	Telemetry TelemetryConfig `mapstructure:"telemetry"`
}

// Load reads and parses the configuration file at path using Viper.
// Supports YAML, JSON, TOML, HCL formats (auto-detected by extension).
// Environment variables with prefix TOCK_MCP_ override file values.
// Example env mappings:
//   - TOCK_MCP_TOCK_BASE_URL → tock.base_url
//   - TOCK_MCP_TOCK_NAMESPACE → tock.namespace
//   - TOCK_MCP_SERVER_ADDR → server.addr
//
// Returns error if the config file cannot be read.
func Load(path string) (*Config, error) {
	v := viper.New()

	setDefaults(v)

	// Environment variable support with prefix
	v.SetEnvPrefix("TOCK_MCP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// Read config file
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	// Unmarshal into struct
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	applyStandardOTelEnv(&cfg)

	return &cfg, nil
}

// LoadWithDefaults reads configuration from path but doesn't fail if file is missing.
// Useful for containerized environments where configuration comes from env vars.
// All values have sensible defaults; file values override defaults; env vars override all.
func LoadWithDefaults(path string) (*Config, error) {
	v := viper.New()

	setDefaults(v)

	// Environment variable support with prefix
	v.SetEnvPrefix("TOCK_MCP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// Try to read config file, but don't fail if it doesn't exist
	if path != "" {
		v.SetConfigFile(path)
		_ = v.ReadInConfig() // Ignore error if file not found
	}

	// Unmarshal into struct
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	applyStandardOTelEnv(&cfg)

	return &cfg, nil
}

// applyStandardOTelEnv applies standard OpenTelemetry environment variables
// over telemetry configuration values. OTEL_SDK_DISABLED disables telemetry.
func applyStandardOTelEnv(cfg *Config) {
	if v := os.Getenv("OTEL_SERVICE_NAME"); v != "" {
		cfg.Telemetry.ServiceName = v
	}
	if v := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"); v != "" {
		cfg.Telemetry.Endpoint = v
	}
	if strings.EqualFold(os.Getenv("OTEL_SDK_DISABLED"), "true") {
		cfg.Telemetry.Enabled = false
	}
}

// setDefaults configures sensible default values for all config keys.
func setDefaults(v *viper.Viper) {
	v.SetDefault("tock.base_url", "http://localhost:8080")
	v.SetDefault("tock.namespace", "")
	v.SetDefault("tock.bot", "")
	v.SetDefault("tock.connector", "web_connector")
	v.SetDefault("tock.user_id", "mcp-user")
	v.SetDefault("tock.prefix_user_id", "")
	v.SetDefault("tock.extra_headers", map[string]interface{}{})
	v.SetDefault("server.addr", ":8083")
	v.SetDefault("server.tool_name", "ask_tock")
	v.SetDefault("server.tool_description", "Ask a question to the Tock documentary chatbot (RAG). Returns the text response and links to source documents.")
	v.SetDefault("server.input_question_description", "Question to ask the Tock chatbot (RAG). Include context, error messages, version, environment, or desired objective if available.")
	v.SetDefault("server.read_header_timeout", 5*time.Second)
	v.SetDefault("server.read_timeout", 15*time.Second)
	v.SetDefault("server.write_timeout", 30*time.Second)
	v.SetDefault("server.idle_timeout", 60*time.Second)
	v.SetDefault("server.shutdown_timeout", 10*time.Second)
	v.SetDefault("server.debug", false)
	v.SetDefault("oauth.enabled", false)
	v.SetDefault("oauth.issuer", "")
	v.SetDefault("oauth.jwks_url", "")
	v.SetDefault("oauth.audience", "")
	v.SetDefault("oauth.required_scopes", []string{})
	v.SetDefault("tock.timeout", 25*time.Second)
	v.SetDefault("telemetry.enabled", false)
	v.SetDefault("telemetry.service_name", "tock-mcp-server")
	v.SetDefault("telemetry.endpoint", "http://localhost:4318")
	v.SetDefault("telemetry.insecure", true)
	v.SetDefault("telemetry.sample_ratio", 1.0)
}
