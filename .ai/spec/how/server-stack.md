# Server Stack

How `korrel8r web` and `korrel8r mcp` compose the HTTP mux, the session/auth middleware, the REST handlers, and the MCP server that calls REST.

## Module Map

| File | Key Symbols | Responsibility |
|---|---|---|
| `cmd/korrel8r/web.go` | `webCmd` | Flag validation, TLS config, session manager choice, route mounting, graceful shutdown. |
| `cmd/korrel8r/mcp.go` | `mcpCmd` | Stdio MCP: single session, in-process REST. |
| `pkg/rest/operations.go` | `API`, `New`, handlers (`GraphNeighbors`, `goals`, `Objects`, `ConsoleEvents`, ...), `check`, `checkTraversal` | REST handler implementations of the generated `ServerInterface`. |
| `pkg/rest/router.go` | `apiMux.HandleFunc`, `Recover` | Wraps each generated route as Recover → session.Middleware → metrics → logger → handler. |
| `pkg/rest/helpers.go` | `TraverseStart`, `Constraint`, `NewGraph`, `ListDomains`, `DomainHelp`, `writeJSON`, `responseWriter` | Converts between API and internal types, and writes JSON. |
| `pkg/rest/console.go` | `ConsoleOK` | Validates and normalizes console payloads. |
| `pkg/rest/logger.go`, `metrics.go`, `profile.go` | | Request logging, `rest.*` metrics, pprof. |
| `pkg/rest/gen-openapi.go` | `ServerInterface`, `HandlerWithOptions` | **Generated** from `korrel8r-openapi.yaml` (oapi-codegen, std-http). |
| `pkg/api/api.go`, `gen-openapi.go` | `BasePath`, `Spec`, `GetSpec`, API types | **Generated** types plus the embedded spec. A separate module. |
| `pkg/api/auth/auth.go` | `HeaderToken`, `WithToken`, `ContextToken`, `UpdateRequest`, `Wrap` | Bearer-token context propagation, inbound and outbound. |
| `pkg/session/session.go` | `Manager`, `poolManager`, `singleManager`, `UpdateRequest`, `Middleware`, `AuthError` | Session lookup and creation, idle cleanup, and request timeout. |
| `pkg/session/console.go` | `consoleEvents`, `ShowInConsole`, `ConsoleEvents`, `ErrNoConsole`, `ErrConsoleBusy` | Console bridge state per session. |
| `pkg/tokenreview/tokenreview.go` | `New`, `User` | TokenReview with a startup permission probe and a 5-minute cache. |
| `pkg/mcp/mcp.go` | `NewServer`, `BindTool`, `newTool`, `ToolNames`, `Instructions` | Tool definitions, schema derivation and validation. |
| `pkg/mcp/client.go` | `Client`, `NewClient`, `NewClientForHandler`, `handlerTransport` | Typed REST client. The in-process transport calls an `http.Handler` directly. |
| `internal/pkg/mcp/metrics.go` | `Metrics` | MCP receiving middleware for `mcp.tool.*` metrics. |

## Data Flow

**REST request**
```
http.Server → ServeMux → Recover → session.Middleware:
    auth.UpdateRequest (Authorization → ctx token)
    session.UpdateRequest: Manager.Get(ctx) → poolManager.id → TokenReview.User → LoadOrStore entry → once: factory() engine
    ctx = WithSession; ctx = engine.WithTimeout(ctx, 0)
  → metrics(path) → logger → generated wrapper (param binding) → API.<Op>
      a.session(r) (from ctx) → session.Engine → engine/traverse → writeJSON
```

**MCP over HTTP** (`/mcp`)
```
ServeMux → Recover → session.Middleware (authenticates; same session as REST)
  → mcp.Server.HTTPHandler → tool handler → validate args
  → Client (NewClientForHandler(mcpRouter)) → auth.Wrap transport re-adds ctx token as Authorization
  → handlerTransport.RoundTrip → mcpRouter (a second rest.New mux) → full REST path above
```

**Stores**: `k8s.GetConfig()` wraps every client transport with `auth.Wrap`, so the token in the request context replaces the Authorization header on outgoing k8s and store HTTP calls.

## Key Abstractions

- **MCP as a REST client** (decision 0002). There is exactly one implementation of each operation's semantics. MCP can also run out-of-process against a remote korrel8r with `NewClient(url, httpClient)`.
- **A second REST mux for MCP.** `web` builds `mcpRouter` with its own `rest.New`, so `/api/v1alpha1` can be disabled (`--rest=false`) while MCP still works.
- **Context-carried identity.** The token travels in `context.Context` (`auth.WithToken`), and the session travels as `session.WithSession`. Nothing is stored in globals.
- **Per-session engine.** `poolManager` maps username → `entry{once, session, err}`. On a failure, `CompareAndSwap` installs a fresh entry so the next request retries.

## Integration Points

| Consumer | Provider | Mechanism |
|---|---|---|
| OpenShift console plugin | REST `/graphs/*`, `/console`, `/console/events` | HTTPS with the user's bearer token. SSE for push. |
| AI agents | `/mcp` or `korrel8r mcp` | MCP streamable HTTP or stdio. |
| External MCP hosts | `pkg/mcp` module | `mcp.NewServer(mcp.NewClient(url, hc), ...)`. |
| Prometheus scrapers | `/metrics` | Unauthenticated. |
| Session manager | Kubernetes API | TokenReview using korrel8r's service account. |

## Implementation Notes

- The session middleware may run twice for an MCP-over-HTTP call (once on `/mcp`, again on the internal REST mux), but `session.UpdateRequest` reuses a session already present in the request context, so the inner pass skips re-authentication and re-applying the request timeout (KI-5 fixed).
- The REST middleware's timeout context is stripped for `GET /console/events` with `context.WithoutCancel`. `context.AfterFunc` then re-attaches client-disconnect cancellation.
- `ShowInConsole` does a non-blocking send on an unbuffered channel. It succeeds only while the SSE loop is waiting in `select`.
- Request bodies are decoded with the standard library `encoding/json` on purpose, because its syntax error messages are part of the API. Responses use the internal `json` package (sonic).
- `Recover` re-panics `http.ErrAbortHandler`. It writes a 500 only if the response has not started.
- `SetConfig` changes the **process-wide** log verbosity, not a per-session one.
- `--unsafe-shared-session` (or the tuning flag) selects `NewSingleManager`. Otherwise `tokenreview.New()` must succeed, or startup panics with guidance.
