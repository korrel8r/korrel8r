# Project Structure

Go workspace (`go.work`) with three modules from this checkout:
- the main module `github.com/korrel8r/korrel8r`;
- `pkg/api`: REST types, the embedded OpenAPI spec, and lightweight token helpers;
- `pkg/mcp`: the MCP server and REST client;

`tools` is a separate module outside the workspace: pinned tool dependencies, built into `_bin/` by `make`.
`doc/` is a separate Hugo module. The application modules require *released* versions of `pkg/api` and `pkg/mcp` for outside consumers. Inside the workspace the local copies are used. Use `GOWORK=off` to check standalone resolution.

## Module Map

| File/Directory | Key Symbols | Responsibility |
|---|---|---|
| `pkg/korrel8r/korrel8r.go` | `Domain`, `GrowingDomain`, `Class`, `IDer`, `Previewer`, `Store`, `Query`, `Object`, `Rule`, `Appender` | Core interfaces. No dependencies on other korrel8r packages except `internal/pkg/json`, `cache` and `unique`. |
| `pkg/korrel8r/constraint.go` | `Constraint`, `Default`, `CompareTime` | Per-request limits and time window, with the hard-wired defaults (1h, queryLimit 10). |
| `pkg/korrel8r/names.go` | `ClassSplit`, `QuerySplit`, `QueryString` | `DOMAIN:CLASS[:DATA]` parsing and formatting (string-interned and cached). |
| `pkg/korrel8r/domains.go` | `Domains` | Concurrent-safe domain registry. Interns parsed queries. |
| `pkg/korrel8r/impl/` | `TypeAssert`, `UnmarshalAs`, `AssertDomainTypes`, `TryStores` | Helpers for writing domains. `TryStores` tries stores in order until one succeeds; the log domain uses it for its LokiStack→direct fallback. |
| `pkg/domains/all.go` | `domains.All` | The list of built-in domains. |
| `pkg/domains/<d>/` | `Domain`, `Class`, `Query`, `Store`, `Object`, `doc.go` | One package per domain. `doc.go` is the user documentation (rendered to the generated `doc.md`). |
| `pkg/config/` | `Config`, `Rule`, `StatusRule`, `Store`, `Tuning`, `Load` | Configuration types and loading (include, alias expansion). Also usable as k8s spec types. |
| `pkg/engine/engine.go` | `Engine`, `Get`, `Rules`, `GraphData`, `RefreshNewClasses`, `WithTimeout` | Runtime holder of domains, stores, templates and the current rule-graph snapshot. |
| `pkg/engine/builder.go` | `Build`, `Builder`, `RuleFactory`, `ruleBuilder` | Fluent engine construction. Resolves config rules and factories into a `ruleState`. |
| `pkg/engine/stores.go` | `storeHolder`, `storeHolders` | Lazy store creation, error tracking, retry back-off, and fan-out over multiple stores per domain. |
| `pkg/engine/template_funcs.go` | `TemplateFuncs` | Engine template functions (`query`, `require`, `k8sRouteHost`, ...). The doc comment generates the template-functions reference. |
| `pkg/engine/traverse/` | `Neighbors`, `Goals`, `Start`, `LimitError`, `traverser` | Concurrent graph search (`how/traversal.md`). |
| `pkg/graph/` | `Data`, `View`, `Graph`, `Node`, `Line`, `Edge`, `Queries`, `Truncation` | Immutable rule topology (`Data`) vs mutable per-search result graph (`Graph`). |
| `pkg/result/` | `Result`, `List`, `Set` | Appenders. `Set` de-duplicates by `IDer`. |
| `pkg/rules/` | `NewTemplateRule`, `NewQuickRule`, `MissingClasses`, helpers | Rule implementations and helpers shared by both rule types. |
| `pkg/rules/quickrules/` | `Rules`, `StatusRules`, `*.qtpl` | Compiled rules (`how/rules-implementation.md`). |
| `pkg/status/` | `status.Rule`, `New` | Status-label rules. |
| `pkg/rest/` | `API`, `New`, `apiMux`, `TraverseStart`, `NewGraph`, `ConsoleOK` | REST handlers on `net/http`. `gen-openapi.go` is generated. |
| `pkg/api/` | `api.Graph`, `api.Start`, `Spec`, `BasePath`; `auth/` | Generated API types and spec. Token context helpers in `auth`. |
| `pkg/mcp/` | `Server`, `NewServer`, `Client`, `NewClientForHandler`, `BindTool`, `ToolNames` | MCP server implemented as a REST client. |
| `pkg/session/` | `Manager`, `Session`, `NewTokenReviewManager`, `NewSingleManager`, `Middleware` | Per-user sessions and the console event bridge. |
| `pkg/tokenreview/` | `TokenReview.User` | Token → username through the k8s TokenReview, with a 5-minute cache. |
| `pkg/memory/` | `Guard`, `NewFromTuning`, `SystemSampler`, `CgroupSampler`, `RuntimeSampler` | Memory-pressure guard that cancels searches. |
| `internal/pkg/prometheus/` | `EffectiveURL`, `CanAccessPrometheusAPI` | SelfSubjectAccessReview-based selection between cluster and tenancy ports. |
| `internal/pkg/loki/` | | Loki/LokiStack client shared by the log and netflow domains. |
| `internal/pkg/tlsprofile/` | `NewTLSConfig` | Maps TLS flags (IANA/OpenSSL names) to a `tls.Config`. |
| `internal/pkg/json/` | `Marshal`, `Unmarshal`, `NewEncoder`, `NewDecoder`, `Valid` | Single place to change the JSON implementation (decision 0006). Wraps `encoding/json`. |
| `internal/pkg/yaml/` | `Marshal`, `Unmarshal`, `UnmarshalStrict` | YAML wrappers over the k8s YAML package. |
| `internal/pkg/logging/` | `Log`, `Init`, `SetVerbose` | logr setup and runtime verbosity. |
| `internal/pkg/test/mock/` | `mock.Domain`, `mock.Store`, `NewStoreConfig` | Mock domain and store used by tests and `mockData` store configs. |
| `internal/pkg/test/domain/` | fixtures, `tests.go`, `benchmarks.go` | Reusable conformance tests and benchmarks for domains. |
| `cmd/korrel8r/` | `rootCmd`, `webCmd`, `mcpCmd`, `newEngineWithConfigsAndGuard` | CLI. Assembles engines, sessions and servers. |
| `cmd/korrel8r-docgen/` | | Generates domain and reference docs. |
| `etc/korrel8r/` | `openshift-svc.yaml`, `openshift-route.yaml`, `rules/` | Shipped configurations. |
| `korrel8r-openapi.yaml` | | REST API source spec. |
| `test/mcp/` | | MCP integration tests. |
| `hack/` | `gen-applyfuncs.sh`, `profile-traversal*`, `benchmark-traverse`, `openshift/`, `kind/` | Generation, profiling, and cluster setup scripts. |
| `doc/dev/` | `traversal-memory.md` | Developer measurement procedures. |

## Key Entry Points

- `cmd/korrel8r/main.go`:
  - `main` → cobra `rootCmd`. On initialization it sets up logging, the controller-runtime logger, profiling and metrics.
  - `newEngineWithConfigsAndGuard` builds the standard engine. Every server session and CLI command uses it.
- `cmd/korrel8r/web.go`: `webCmd.Run` loads the config, starts the memory guard, chooses a session manager, mounts `/metrics`, the REST routes (`rest.New`) and `/mcp`, then runs `ListenAndServe[TLS]`.
- `cmd/korrel8r/mcp.go`: `mcpCmd.Run` uses a single-session REST mux, `mcp.NewClientForHandler`, and `ServeStdio`.
- `cmd/korrel8r/get.go`: the `objects`, `neighbors` and `goals` CLI commands call `engine.Get`, `traverse.Neighbors` and `traverse.Goals` directly, without REST.
- Library entry point: `engine.Build().Domains(...).Config(...).RuleFactory(quickrules.Rules).Engine()`, then `traverse.Neighbors`/`traverse.Goals`.

## Naming Conventions

- A domain package exports a package-level `Domain` value plus `Class`, `Query`, `Store` and `Object` types. Store config keys are `StoreKey*` constants.
- `*_cluster_test.go` and test names ending in `_cluster` need a live cluster. They are skipped with `NO_CLUSTER=1`.
- Generated files: `gen-*.go`, `*.qtpl.go`, `pkg/rules/quickrules/applyfuncs.go`, `pkg/domains/*/doc.md`, `internal/pkg/build/version.txt`. Edit their sources and run `make generate`.
- Methods with an `LH` suffix (for example `ensureLH`) must be called with the lock held.
- Rule and metric attribute values are immutable, and precomputed per rule-graph snapshot.
