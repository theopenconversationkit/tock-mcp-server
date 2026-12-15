package mcp

import (
	"context"
	crand "crypto/rand"
	"log"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/theopenconversationkit/tock-mcp-server/config"
	"github.com/theopenconversationkit/tock-mcp-server/tock"
)

// sanitizeHeaders returns a copy of headers with sensitive values masked.
// It is used for debug logs so credentials are not written in clear text.
func sanitizeHeaders(headers map[string]string) map[string]string {
	if headers == nil {
		return nil
	}
	sensitive := map[string]bool{
		"authorization":       true,
		"proxy-authorization": true,
		"cookie":              true,
		"set-cookie":          true,
		"x-api-key":           true,
		"api-key":             true,
	}
	sanitized := make(map[string]string, len(headers))
	for name, value := range headers {
		if sensitive[strings.ToLower(strings.TrimSpace(name))] {
			sanitized[name] = "[REDACTED]"
			continue
		}
		sanitized[name] = value
	}
	return sanitized
}

// RegisterTool registers the ask_tock tool on the given MCP server.
// It uses the provided Tock client to query the Tock API and formats responses as Markdown.
// The tool name, description, and input question description are all configurable via
// the ServerConfig (config.yaml: server.tool_name, server.tool_description, server.input_question_description).
func RegisterTool(server *mcp.Server, tockClient *tock.Client, serverCfg config.ServerConfig) {
	// Use the name and description from the config file, or fall back to sensible defaults.
	toolName := serverCfg.ToolName
	if strings.TrimSpace(toolName) == "" {
		toolName = "ask_tock"
	}
	toolDescription := serverCfg.ToolDescription
	if strings.TrimSpace(toolDescription) == "" {
		toolDescription = "Ask a question to the Tock documentary chatbot (RAG). Returns the text response and links to source documents."
	}
	inputQuestionDescription := serverCfg.InputQuestionDescription
	if strings.TrimSpace(inputQuestionDescription) == "" {
		inputQuestionDescription = "Question to ask the Tock chatbot (RAG). Include context, error messages, version, environment, or desired objective if available."
	}

	// Build the input schema dynamically so that inputQuestionDescription
	// from the config file is reflected in the tool definition exposed to AI clients.
	inputSchema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"question": map[string]interface{}{
				"type":        "string",
				"description": inputQuestionDescription,
			},
			"headers": map[string]interface{}{
				"type":                 "object",
				"description":          "Optional values for the extra HTTP headers declared in the server configuration (e.g. X-Toki-Filter, X-Toki-Origin). Unknown keys are silently ignored.",
				"additionalProperties": map[string]interface{}{"type": "string"},
			},
		},
		"required":             []string{"question"},
		"additionalProperties": false,
	}

	tracer := otel.Tracer("github.com/theopenconversationkit/tock-mcp-server/mcp")
	meter := otel.Meter("github.com/theopenconversationkit/tock-mcp-server/mcp")
	toolCalls, _ := meter.Int64Counter(
		"mcp.tool.calls",
		metric.WithDescription("Number of MCP tool calls."),
	)
	toolDuration, _ := meter.Float64Histogram(
		"mcp.tool.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of MCP tool calls."),
	)

	// Register the ask_tock tool: takes a question string and returns the
	// Tock RAG answer formatted as Markdown text.
	mcp.AddTool(
		server,
		&mcp.Tool{
			Name:        toolName,
			Description: toolDescription,
			InputSchema: inputSchema,
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:    true,
				DestructiveHint: new(false),
				IdempotentHint:  true,
			},
		},
		func(ctx context.Context, req *mcp.CallToolRequest, args AskTockArgs) (*mcp.CallToolResult, any, error) {
			start := time.Now()
			ctx, span := tracer.Start(ctx, "mcp.tool."+toolName, trace.WithAttributes(
				attribute.String("mcp.tool.name", toolName),
			))
			status := "success"
			defer func() {
				span.End()
				attrs := metric.WithAttributes(
					attribute.String("mcp.tool.name", toolName),
					attribute.String("status", status),
				)
				if toolDuration != nil {
					toolDuration.Record(ctx, time.Since(start).Seconds(), attrs)
				}
				if toolCalls != nil {
					toolCalls.Add(ctx, 1, attrs)
				}
			}()

			if strings.TrimSpace(args.Question) == "" {
				status = "error"
				span.SetStatus(codes.Error, "empty_question")
				return &mcp.CallToolResult{
					IsError: true,
					Content: []mcp.Content{
						&mcp.TextContent{Text: "Question cannot be empty."},
					},
				}, nil, nil
			}

			conversationID := ""
			if req.Session != nil {
				conversationID = req.Session.ID()
			}
			if conversationID == "" {
				// Clients without a persistent MCP session get a unique ID per request.
				conversationID = crand.Text()
			}
			userID := tockClient.ResolveUserID(conversationID)

			if serverCfg.Debug {
				log.Printf("[ask_tock] user_id: %q question: %q headers: %v", userID, args.Question, sanitizeHeaders(args.Headers))
			}

			// Créer un contexte avec un timeout explicite pour l'appel Tock,
			// car le WriteTimeout du serveur HTTP ne cancel pas le ctx du handler.
			//tockCtx, cancel := context.WithTimeout(ctx, serverCfg.WriteTimeout)
			//defer cancel()

			tockResp, err := tockClient.Ask(ctx, args.Question, userID, args.Headers)
			if err != nil {
				status = "error"
				span.SetStatus(codes.Error, "tock_error")
				if ctx.Err() == context.DeadlineExceeded || ctx.Err() == context.Canceled {
					log.Printf("[ask_tock] timeout: Tock API did not respond within %s", serverCfg.WriteTimeout)
				} else {
					log.Printf("[ask_tock] error calling Tock: %v", err)
				}
				return &mcp.CallToolResult{
					IsError: true,
					Content: []mcp.Content{
						&mcp.TextContent{Text: "Tock error: unable to retrieve an answer from Tock."},
					},
				}, nil, nil
			}

			formatted := tock.FormatResponse(tockResp)
			if serverCfg.Debug {
				log.Printf("[ask_tock] response: %q", formatted)
			}

			return &mcp.CallToolResult{
				Content: []mcp.Content{
					&mcp.TextContent{Text: formatted},
				},
			}, nil, nil
		},
	)
}
