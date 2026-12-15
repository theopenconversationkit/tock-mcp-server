package tock

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/textproto"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/theopenconversationkit/tock-mcp-server/config"
)

// maxDebugBodyLength limits the size of request/response bodies written to debug logs.
const maxDebugBodyLength = 4096

// Client wraps an HTTP client and the Tock connection configuration.
type Client struct {
	cfg          config.TockConfig
	http         *http.Client
	debug        bool
	errCounter   metric.Int64Counter
	durationHist metric.Float64Histogram
}

// NewClient creates a Client ready to query the given Tock configuration.
// When debug is true, HTTP requests and responses are logged.
func NewClient(cfg config.TockConfig, debug bool) *Client {
	meter := otel.Meter("github.com/theopenconversationkit/tock-mcp-server/tock")
	errCounter, _ := meter.Int64Counter(
		"tock.http.client.errors",
		metric.WithDescription("Number of failed HTTP requests to the Tock web-connector."),
	)
	durationHist, _ := meter.Float64Histogram(
		"tock.http.client.request.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of HTTP requests to the Tock web-connector."),
	)
	return &Client{
		cfg:          cfg,
		debug:        debug,
		errCounter:   errCounter,
		durationHist: durationHist,
		http: &http.Client{
			Timeout:   cfg.Timeout,
			Transport: otelhttp.NewTransport(http.DefaultTransport),
		},
	}
}

// truncateForLog returns s truncated to maxDebugBodyLength bytes for safe logging.
func truncateForLog(s string) string {
	if len(s) <= maxDebugBodyLength {
		return s
	}
	return s[:maxDebugBodyLength] + fmt.Sprintf("...(truncated, %d bytes total)", len(s))
}

// ResolveUserID builds the Tock user ID for a conversation ID.
func (t *Client) ResolveUserID(conversationID string) string {
	return t.cfg.ResolveUserID(conversationID)
}

// Ask sends question to the Tock web-connector and returns the structured response.
// The URL is built from the configured namespace, bot and connector identifiers.
// userID is the caller identifier sent to Tock; when empty it falls back to the configured UserID.
// callHeaders provides per-call values for the extra headers declared in ExtraHeaders;
// they override the default values from the configuration.
// Only headers declared in ExtraHeaders are forwarded (unknown keys in callHeaders are ignored).
func (t *Client) Ask(ctx context.Context, question, userID string, callHeaders map[string]string) (result *Response, retErr error) {
	start := time.Now()
	defer func() {
		attrs := metric.WithAttributes(attribute.String("operation", "ask"))
		if t.durationHist != nil {
			t.durationHist.Record(ctx, time.Since(start).Seconds(), attrs)
		}
		if retErr != nil && t.errCounter != nil {
			t.errCounter.Add(ctx, 1, attrs)
		}
	}()

	// Build the endpoint: <base_url>/io/<namespace>/<bot>/<connector>
	url := fmt.Sprintf(
		"%s/io/%s/%s/%s",
		strings.TrimRight(t.cfg.BaseURL, "/"),
		t.cfg.Namespace,
		t.cfg.Bot,
		t.cfg.Connector,
	)

	if userID == "" {
		userID = t.cfg.UserID
	}

	body, err := json.Marshal(Query{Query: question, UserID: userID})
	if err != nil {
		return nil, err
	}

	if t.debug {
		log.Printf("[tock-client] request: POST %s body=%s", url, truncateForLog(string(body)))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	// Merge extra headers: config default is overridden by the call-time value when non-empty.
	// Only header names declared in ExtraHeaders are forwarded (allowlist).
	// Matching is case-insensitive to avoid subtle config/runtime header casing issues.
	callOverrides := make(map[string]string, len(callHeaders))
	for name, value := range callHeaders {
		callOverrides[textproto.CanonicalMIMEHeaderKey(name)] = value
	}

	for name, defaultVal := range t.cfg.ExtraHeaders {
		canonicalName := textproto.CanonicalMIMEHeaderKey(name)
		val := defaultVal
		if v, ok := callOverrides[canonicalName]; ok && v != "" {
			val = v
		}
		if val != "" {
			req.Header.Set(canonicalName, val)
		}
	}

	resp, err := t.http.Do(req)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			log.Printf("[tock-client] request timed out: context deadline exceeded (WriteTimeout likely reached)")
		} else if ctx.Err() == context.Canceled {
			log.Printf("[tock-client] request canceled: context was canceled")
		} else {
			log.Printf("[tock-client] request failed: %v", err)
		}
		return nil, fmt.Errorf("Tock call: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("[tock-client] failed to read response body: %v", err)
		return nil, err
	}

	if t.debug {
		log.Printf("[tock-client] response: status=%d body=%s", resp.StatusCode, truncateForLog(string(raw)))
	}

	// Treat any non-2xx status as a hard error and surface the body for debugging.
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("[tock-client] unexpected status %d from %s", resp.StatusCode, url)
		return nil, fmt.Errorf("tock status=%d body=%s", resp.StatusCode, string(raw))
	}

	var tockResp Response
	if err := json.Unmarshal(raw, &tockResp); err != nil {
		return nil, fmt.Errorf("parse Tock response: %w", err)
	}

	return &tockResp, nil
}
