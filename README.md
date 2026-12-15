# tock-mcp-server
MCP server for T.O.C.K. web-connector

```mermaid
flowchart LR
        
    subgraph T.O.C.K.
        web_connector_One[Web Connector for bot One]
        web_connector_Two[Web Connector for bot Two]
    end
    MCP_Server_One[T.O.C.K. MCP Server]
    MCP_Server_Two[T.O.C.K. MCP Server]
    AI_Client_One[Agent / Copilot / AI Client]

    AI_Client_One --> MCP_Server_One
    AI_Client_One --> MCP_Server_Two
    MCP_Server_One --> web_connector_One
    MCP_Server_Two --> web_connector_Two
```

## Building the server

```bash
make build-servers
```

## Running the server

```bash
make run-tock-mcp
```

## Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/mcp` | JSON-RPC (stateless, used by most MCP clients) |
| `GET`  | `/mcp` | SSE stream (server-sent events, used by streaming-capable clients) |
| `GET`  | `/health` | Health check — returns `{"status":"ok"}` |

Both transports support all standard MCP methods including `ping`, `initialize`, and `tools/call`.

## Configuration

The server expects a YAML configuration file with the following structure:

```yaml
tock:
  # Base URL of the Tock instance (no trailing slash)
  base_url: "https://<bot-api-host>"
  # Tock namespace
  namespace: "app"
  # Bot name
  bot: "howtonet"
  # Web-connector identifier
  connector: "web"
  # Prefix for the per-conversation user ID sent to Tock:
  # "<prefix_user_id>-<conversation_id>".
  prefix_user_id: "mcp-user-001"
  # Legacy fixed user ID, used as the prefix when prefix_user_id is omitted.
  # user_id: "mcp-user-001"
  # Optional extra HTTP headers forwarded to the Tock web-connector.
  # The value is the default used when the MCP caller does not provide one.
  # Leave empty ("") to make the header optional with no default.
  # extra_headers:
  #  X-Toki-Origin: "github-copilot"   # always sent; can be overridden by the caller
  #  X-Toki-Filter: ""                 # no default — provided by the caller if needed

server:
  # HTTP listen address of the MCP server
  addr: ":8083"
  # Name of the MCP tool exposed to AI clients.
  # Defaults to "ask_tock" if empty or omitted.
  tool_name: "ask_tock"
  # Description of the MCP tool shown to AI clients.
  # This text helps the AI decide when and how to call the tool.
  # Defaults to a built-in description if empty or omitted.
  tool_description: "Ask a question to the Tock documentary chatbot (RAG). Returns the text response and links to source documents."
  # Description of the "question" parameter expected by the tool.
  # This text guides the AI on what information to include in the question for better answers.
  input_question_description: "Question about Tock. Include context, error messages, version, environment or goal if available."
  # Enable verbose debug logs (tool questions/answers and Tock HTTP requests/responses).
  debug: false
  # HTTP server timeouts (Go duration format: "5s", "1m30s", …).
  # All fields are optional — the values below are the defaults.
  # read_header_timeout: "5s"
  # read_timeout: "15s"
  # write_timeout: "30s"
  # idle_timeout: "60s"
  # shutdown_timeout: "10s"

# OAuth 2.1 Resource Server (optional).
# When enabled, every request to /mcp must carry a valid Bearer token.
# The /health endpoint is never protected.
# Recommended in production when exposed externally: enable OAuth and set
# audience and required_scopes to restrict access.
oauth:
  enabled: false
  # Token issuer (iss claim). Also used for OIDC Discovery when jwks_url is empty.
  # Example: "https://auth.example.com/realms/my-realm"
  issuer: ""
  # Explicit JWKS endpoint URL.
  # If empty, the server derives it automatically via OIDC Discovery ({issuer}/.well-known/openid-configuration).
  # Example: "https://auth.example.com/realms/my-realm/protocol/openid-connect/certs"
  jwks_url: ""
  # Expected audience (aud claim). Leave empty to skip audience verification.
  audience: ""
  # Scopes that must be present in the token's "scope" claim.
  # Leave empty to skip scope verification.
  required_scopes: []
```

### OpenTelemetry

The server can export traces and metrics over OTLP/HTTP. It is disabled by default.

```yaml
telemetry:
  enabled: false
  service_name: "tock-mcp-server"
  endpoint: "http://localhost:4318"
  insecure: true
  sample_ratio: 1.0
```

Standard OpenTelemetry environment variables take precedence:
`OTEL_SERVICE_NAME`, `OTEL_EXPORTER_OTLP_ENDPOINT`, and `OTEL_SDK_DISABLED=true`.
`TOCK_MCP_TELEMETRY_*` variables are also supported (e.g. `TOCK_MCP_TELEMETRY_ENABLED=true`).

Instrumentation covers HTTP requests on `/mcp`, MCP tool calls, and outbound HTTP calls to Tock, with W3C `traceparent` propagation. Questions, answers, headers, and tokens are never recorded in telemetry attributes.

> **Tip:** Customise `tool_name` and `tool_description` to match the domain of your Tock bot so that AI assistants can better decide when to invoke the tool.

### Server timeouts reference

| Key | Default | Description |
|-----|---------|-------------|
| `server.read_header_timeout` | `5s` | Maximum time to read request headers |
| `server.read_timeout` | `15s` | Maximum time to read the full request body |
| `server.write_timeout` | `30s` | Maximum time to write the response |
| `server.idle_timeout` | `60s` | Maximum keep-alive idle time between requests |
| `server.shutdown_timeout` | `10s` | Graceful shutdown deadline for in-flight requests |

All timeouts accept the [Go duration format](https://pkg.go.dev/time#ParseDuration): `"5s"`, `"1m"`, `"1m30s"`, etc.

### OAuth 2.1 reference

| Key | Default | Description |
|-----|---------|-------------|
| `oauth.enabled` | `false` | Enable Bearer token validation on `/mcp` |
| `oauth.issuer` | `""` | Expected `iss` claim; used for OIDC Discovery when `jwks_url` is empty |
| `oauth.jwks_url` | `""` | Explicit JWKS endpoint URL (overrides OIDC Discovery) |
| `oauth.audience` | `""` | Expected `aud` claim — leave empty to skip |
| `oauth.required_scopes` | `[]` | Scopes that must appear in the token's `scope` claim |

Environment variable equivalents (override any file value):

```bash
TOCK_MCP_OAUTH_ENABLED=true
TOCK_MCP_OAUTH_ISSUER=https://auth.example.com/realms/my-realm
TOCK_MCP_OAUTH_JWKS_URL=https://auth.example.com/realms/my-realm/protocol/openid-connect/certs
TOCK_MCP_OAUTH_AUDIENCE=tock-mcp-server
TOCK_MCP_OAUTH_REQUIRED_SCOPES=read,write
```

## Docker image (scratch)

The image is built with a `scratch` runtime and expects a configuration file available at `/config/config.yaml`.

`config.yaml`
```yaml
tock:
  # Base URL of the Tock instance (no trailing slash)
  base_url: "https://<bot-api-endpoint>"
  # Tock namespace
  namespace: "app"
  # Bot name
  bot: "howtonet"
  # Web-connector identifier
  connector: "web"
  # Prefix for the per-conversation user ID sent to Tock
  prefix_user_id: "mcp-user-001"

server:
  # HTTP listen address of the MCP server
  addr: ":8083"
  # Name and description of the MCP tool (optional — defaults shown below)
  tool_name: "ask_tock"
  tool_description: "Ask a question to the Tock documentary chatbot (RAG). Returns the text response and links to source documents."
  input_question_description: "Question about Tock. Include context, error messages, version, environment or goal if available."
  # Enable verbose debug logs (tool questions/answers and Tock HTTP requests/responses).
  debug: false
  # HTTP timeouts are optional — uncomment to override defaults
  # read_header_timeout: "5s"
  # read_timeout: "15s"
  # write_timeout: "30s"
  # idle_timeout: "60s"
  # shutdown_timeout: "10s"

# OAuth 2.1 — optional, disabled by default
# oauth:
#   enabled: true
#   issuer: "https://auth.example.com/realms/my-realm"
#   audience: "tock-mcp-server"
#   required_scopes: []

# OpenTelemetry OTLP/HTTP — optional, disabled by default
# telemetry:
#   enabled: true
#   service_name: "tock-mcp-server"
#   endpoint: "http://otel-collector:4318"
#   insecure: true
#   sample_ratio: 1.0
```

```bash
docker run --rm -p 8083:8083 \
  -v "$(pwd)/config.yaml:/config/config.yaml:ro" \
  ghcr.io/theopenconversationkit/tock-mcp-server:v0.5.0
```

Build locally:

```bash
docker build -t tock-mcp-server:local .
```

Run locally with a mounted config file:

```bash
docker run --rm -p 8083:8083 \
  -v "$(pwd)/config.yaml:/config/config.yaml:ro" \
  tock-mcp-server:local
```

## Deploying on Kubernetes (ConfigMap)

### with manifest
The container does not embed `config.yaml`, so each environment can mount its own ConfigMap.

Use the provided manifest:

```bash
kubectl apply -f k8s/tock-mcp-server.yaml
```

Example (extract):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: tock-mcp-config
data:
  config.yaml: |
    tock:
      base_url: "https://demo.tock.ai"
      namespace: "app"
      bot: "howtonet"
      connector: "howtonetweb"
      prefix_user_id: "mcp-user-001"
    server:
      addr: ":8083"
      tool_name: "ask_tock"
      tool_description: "Ask a question to the Tock documentary chatbot (RAG). Returns the text response and links to source documents."
      input_question_description: "Question about Tock. Include context, error messages, version, environment or goal if available."
      # read_header_timeout: "5s"
      # read_timeout: "15s"
      # write_timeout: "30s"
      # idle_timeout: "60s"
      # shutdown_timeout: "10s"
    # oauth:
    #   enabled: true
    #   issuer: "https://auth.example.com/realms/my-realm"
    #   audience: "tock-mcp-server"
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: tock-mcp-server
spec:
  replicas: 1
  selector:
    matchLabels:
      app: tock-mcp-server
  template:
    metadata:
      labels:
        app: tock-mcp-server
    spec:
      containers:
        - name: tock-mcp-server
          image: ghcr.io/theopenconversationkit/tock-mcp-server:v0.7.1
          args: ["-config", "/config/config.yaml", "-addr", ":8083"]
          volumeMounts:
            - name: config
              mountPath: /config
              readOnly: true
      volumes:
        - name: config
          configMap:
            name: tock-mcp-config
```

### With Helm chart

The Helm chart is published to the GHCR OCI registry on every version tag and is also available locally in `k8s/chart/`.

**Install from the OCI registry (recommended):**

```bash
helm install tock-mcp oci://ghcr.io/theopenconversationkit/charts/tock-mcp-server \
  --version <version> -f values.yaml
```

**Install from local source:**

```bash
helm install tock-mcp ./k8s/chart -f values.yaml
```

```yaml
config:
  tock:
    base_url: "https://tock.my-company.com"
    namespace: "app"
    bot: "my-bot"
    connector: "web"
    prefix_user_id: "mcp-prod"
  server:
    tool_name: "ask_tock"
    tool_description: "Ask a question to the Tock documentary chatbot (RAG). Returns the text response and links to source documents."
    input_question_description: "Question about Tock. Include context, error messages, version, environment or goal if available."
    # read_header_timeout: "5s"
    # read_timeout: "15s"
    # write_timeout: "30s"
    # idle_timeout: "60s"
    # shutdown_timeout: "10s"
  # oauth:
  #   enabled: true
  #   issuer: "https://auth.example.com/realms/my-realm"
  #   audience: "tock-mcp-server"

ingress:
  enabled: true
  className: nginx
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
  hosts:
    - host: tock-mcp.my-company.com
      paths:
        - path: /mcp
          pathType: Prefix
  tls:
    - secretName: tock-mcp-tls
      hosts:
        - tock-mcp.my-company.com
```
