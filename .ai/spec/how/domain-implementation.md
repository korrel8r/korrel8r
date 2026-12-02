# Domain Implementation

How domain packages are structured, what helpers exist, and the non-obvious mechanics in specific domains (k8s CRD watch, Prometheus access-level selection, log fallback).

## Module Map

| File | Key Symbols | Responsibility |
|---|---|---|
| `pkg/domains/all.go` | `All` | Registration list. Adding a domain means adding it here, and possibly in `cmd/korrel8r/main.go`. |
| `pkg/domains/<d>/<d>.go` | `Domain`, `domain`, `Class`, `Query`, `Store`, `Object`, `StoreKey*` | Domain implementation. |
| `pkg/domains/<d>/doc.go` | package comment | User documentation. It is also the `Domain.Description()` text, and is rendered to the generated `doc.md`. |
| `pkg/domains/<d>/template_funcs.go` | `TemplateFuncs()` | Optional template functions. They are merged into the engine when the domain is registered. |
| `pkg/korrel8r/impl/` | `AssertDomainTypes`, `TypeAssert`, `UnmarshalAs`, `TryStores` | Compile-time interface checks, decoding, and ordered store fallback. |
| `internal/pkg/test/domain/` | `fixture.go`, `tests.go`, `benchmarks.go` | Shared conformance tests and benchmarks for domains. |
| `internal/pkg/test/mock/` | `mock.Domain`, `mock.Store`, `NewStoreConfig` | Mock stores (`mockData`) and a mock domain for engine/traverse tests. |
| `pkg/domains/k8s/k8s.go` | `domain.addClasses`, `refresh`, `ClassVersion`, `NewStore`, `Store.Get`, `stripUnused` | API discovery → classes. Get or list objects. Strip `managedFields`. |
| `pkg/domains/k8s/crd_watch.go` | `startWatch`, `watchClasses`, `watchCRDs`, `crdWatcher` | Watches CRDs, debounces for 1s, then refreshes discovery and bumps the version. |
| `pkg/domains/k8s/client.go` | `GetConfig`, `NewClient`, `NewHTTPClient` | Shared k8s REST config. QPS/Burst 1000, wrapped with `auth.Wrap`. HTTP client with an optional CA. |
| `internal/pkg/prometheus/prometheus.go` | `EffectiveURL`, `CanAccessPrometheusAPI`, `NamespacedPort` | SelfSubjectAccessReview → port 9091 or 9092, with a 10-minute TTL cache per token. |
| `pkg/domains/alert/alert.go` | `Store`, `alertmanagerAPIForAccess`, `namespaceInjectingTransport`, `getLokiRules` | Prometheus rules + Alertmanager + Loki ruler merge, and tenancy handling. |
| `pkg/domains/log/log.go` | `Store = impl.TryStores`, `Query.direct` | Store list: Loki/LokiStack first, then direct. Queries are a container selector or LogQL. |
| `pkg/domains/log/direct_store.go` | `newDirectStore`, `ContainerSelector.LogQL(Dialect)` | Reads pod logs through the k8s API. `LogQL` builds a ViaQ, OTEL or both-format query from a selector (`dialectFormats`). |
| `pkg/domains/log/loki_store.go`, `dialect.go` | `lokiStore.Get`, `dialectDetector.Detect`, `Dialect` | Loki/LokiStack stores. Selector queries are translated per detected format (`GET /loki/api/v1/labels`, per-tenant TTL cache): ViaQ, OTEL, or Both. Raw LogQL is passed through. |
| `internal/pkg/loki/loki.go` | `Client.Labels`, `Get`, `GetStack` | Loki HTTP client. |
| `pkg/domains/metric/metric.go`, `query.go` | `Store.queryTarget`, query parsing with `?namespace=` | Chooses the cluster or namespaced URL. Uses metricsql to parse PromQL. |
| `pkg/domains/trace/tempo.go` | Tempo client | TraceQL and trace-ID queries. |

## Data Flow

**k8s class growth**:
```
NewStore → startWatch (if not already healthy) → goroutine watchClasses
  watchCRDs: watch CRD list → on events wait refreshDelay (1s) → refresh(discovery) → addClasses → version++
  watch ends → restart; start failure → back-off 5s doubling to 5m
engine.currentRules() → RefreshNewClasses sees version change → rebuildRules
```

**Prometheus-backed store request**: `Store.Get(ctx)` → `prometheus.EffectiveURL(ctx, baseURL, k8sClient)` → SAR as the caller (ctx token, via the auth-wrapped client) → cached allow/deny → port substitution → request with the ctx token. Alertmanager on 9092 also injects `namespace` parameters with `namespaceInjectingTransport`.

**Log fallback**: `TryStores.Get` tries each store in order and returns on the first success. Errors are joined only if all of them fail.

## Key Abstractions

- **The domain is a singleton package value** (`k8s.Domain`, `log.Domain`, ...). Classes are small comparable values. k8s `Class` is a `schema.GroupVersionKind`.
- **The store is created from a string map** through `Domain.Store(config any)`. The engine passes the template-expanded `config.Store`.
- **Optional interfaces** are discovered by type assertion: `IDer`, `Previewer`, `GrowingDomain`, and `TemplateFuncs() map[string]any`.

## Integration Points

| Consumer | Provider | Mechanism |
|---|---|---|
| engine | `Domain.Store`, `Store.Get` | Through `storeHolder`. |
| rules/quickrules | domain `Object` types, k8s helpers | Type assertions in `.qtpl` code blocks. |
| alert, metric, incident, log | `k8s.GetConfig`/`NewHTTPClient` | Shared credentials and CA handling. |
| docs | `doc.go` package comments | `make generate` → `doc.md` → `doc/content/docs/reference/domains/`. |

## Implementation Notes

- Use the closest existing domain as the model for a new one, and add package-local tests and testdata. Domain tests with `_cluster` in their name need a live cluster.
- The k8s CRD watcher outlives store re-creation. A healthy watcher is kept, and only a failing one is replaced.
- `Domain.Classes()` for k8s reflects discovery at the time of the call. Rules with a wildcard class spec (`classes` omitted) pick up new classes only when the rules are rebuilt.
- `stripUnused` removes `managedFields` because it dominates retained memory in large results (see `retained_heap_test.go`).
- Log attribute sanitization (`[A-Za-z0-9_:]`) is needed for LogQL label compatibility. Selectors generated by rules must use the sanitized names.
- Store errors should be returned (so that `storeHolder` resets and retries), and "not found" should return an empty result.
