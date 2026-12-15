# System Overview

Korrel8r correlates Kubernetes resources and observability signals. It starts from objects, or from queries that return objects, of one class. It then applies rules to generate queries for related classes, runs those queries against the configured stores, and repeats. The result is a graph: nodes are classes with their result objects and the queries that produced them, and edges are the rules that linked them. Two search modes are supported. **Neighborhood** search returns everything reachable within N rule hops. **Goal** search returns paths from the start to the requested goal classes. Korrel8r reads data only. It never modifies stores or the cluster.

## Behavioral Rules

### System role

1. Korrel8r MUST NOT write to any store or cluster resource. All store access is read-only (queries/list/get). The only cluster writes are the authentication and authorization review objects `TokenReview` and `SelfSubjectAccessReview`, which are not persisted.
2. Correlation is driven entirely by rules. Korrel8r MUST NOT infer relationships that no rule expresses.
3. A relationship found by korrel8r is a rule-based association, not proof of causation. User-facing descriptions, including MCP instructions, say so.

### Component inventory

4. Built-in domains: `k8s`, `log`, `netflow`, `trace`, `alert`, `metric` and `incident`. A `mock` domain is also registered by the CLI, for testing with mock data. See `what/domains.md`.
5. Rules come from two sources that are merged into one rule graph: rules compiled into the binary (quickrules), and template rules from configuration files. See `what/rules.md`.
6. Interfaces: the CLI (`what/cli.md`), the REST API under `/api/v1alpha1` (`what/rest-api.md`), MCP over streamable HTTP at `/mcp` and over stdio (`what/mcp.md`), Prometheus metrics at `/metrics`, and the Go library (`pkg/...`).
7. MCP tools have exactly the same semantics as the corresponding REST operations, because MCP is served by calling the REST API. See `what/mcp.md` and decision 0002.

### Lifecycle

8. At startup the configuration is loaded from `--config`, otherwise `$KORREL8R_CONFIG`, otherwise `/etc/korrel8r/korrel8r.yaml`. Any include files are loaded too. An invalid configuration is a fatal startup error.
9. Store connection failures MUST NOT prevent startup. Stores are created on demand, recreated after errors, and rate-limited by `tuning.storeRetryInterval`.
10. Classes can be added at runtime (for example, the k8s domain adds classes when CRDs are created). The rule graph is rebuilt automatically so that rules referring to new classes take effect without a restart. Classes are never removed at runtime.
11. In server mode each authenticated user has an isolated session with its own engine instance. See `what/sessions-and-security.md`.
12. On SIGINT or SIGTERM the server shuts down gracefully, waiting up to 1 second for in-flight requests.

### Resource protection

13. Searches are bounded by per-query, per-class and per-traversal limits, by request timeouts, and by a process-wide memory-pressure guard. Per-class and per-traversal limits are unlimited by default. When a limit, the request timeout, or memory pressure stops a search early, the result is a successful **partial** graph annotated with truncation metadata, not an error. See `what/correlation-search.md`.

### Self-monitoring

14. Korrel8r exports OpenTelemetry metrics through a Prometheus endpoint at `GET /metrics`, which is not authenticated. It can also push to an OTLP collector (`--otel-collector`) or write them to a file (`--metric-file`). Instrument families:
    - `rest.requests`, `rest.request.duration` and `rest.active.requests`
    - `mcp.tool.calls` and `mcp.tool.duration`
    - `engine.store.get` and `engine.store.get.duration`, with `domain` and `status` attributes
    - `traverse.rules`, `traverse.queries`, `traverse.duplicate_queries`, `traverse.accepted_queries`, `traverse.retained_objects` and `traverse.limit_exceeded`
    - `memory_pressure.transitions`, `memory_pressure.search_cancellations` and `memory_pressure.active_searches`

    The reference is generated into `doc/content/docs/reference/metrics/`.

## Configuration Surface

- `--config` / `-c`, or the `KORREL8R_CONFIG` environment variable: configuration file or URL. The default is `/etc/korrel8r/korrel8r.yaml`.
- Configuration file sections are `stores`, `rules`, `statusRules`, `aliases`, `templates`, `include` and `tuning`. See `what/configuration.md`.
- Built-in configurations ship in `etc/korrel8r/`:
  - `openshift-svc.yaml`: in-cluster service URLs with the service CA.
  - `openshift-route.yaml`: out-of-cluster access that discovers store hosts from OpenShift Routes, and enables direct log access.
- `GOMEMLIMIT`: when set, it is monitored by the memory-pressure guard. Korrel8r does not set it.

## Constraints

- Domain and class names MUST NOT contain `:`, whitespace, or URL-unsafe characters (`<>#%{}|^[]`).
- The query string format `DOMAIN:CLASS:DATA` is a public contract used by REST, MCP, the CLI, rules and the console. The format of DATA (the selector) is defined by each domain and may contain any characters, including spaces and `:`.
- The REST API version is `v1alpha1`. The OpenAPI document `korrel8r-openapi.yaml` is the source of truth for request and response schemas.
- `pkg/api` and `pkg/mcp` are separately versioned Go modules that external clients import. Their public types and behavior are compatibility surfaces. See decision 0002.

## Planned Changes

| Ticket | Summary |
|---|---|
| #279 | Support wildcard goal class names for `POST /lists/goals`. |
| #268 | Allow cluster integration tests without requiring an external cluster. |
| #584 | Full OTEL attribute support for log, metric and alert correlation (PR #435 and store-level dialect detection). |
| #225 | Follow the trace-id field from logs to trace spans. Depends on #584. |
| #154 | Trace domain: handle a dynamic store location and tenant. |
