# Engine

How an `engine.Engine` is assembled, how it holds rules and stores, and how it rebuilds rules when classes appear.

## Module Map

| File | Key Symbols | Responsibility |
|---|---|---|
| `pkg/engine/builder.go` | `Build`, `Builder.{Domains, Stores, StoreConfigs, Rules, Config, ConfigFile, Tuning, RuleFactory, StatusRuleFactory, SearchGuard, Engine}` | Fluent construction. Accumulates errors in `b.err`. `Engine()` returns the engine and resets the builder. |
| `pkg/engine/builder.go` | `ruleBuilder`, `Engine.buildRules`, `configRule`, `configStatusRule`, `classes` | Resolves config rules, rule factories and status rules into a `ruleState`. |
| `pkg/engine/engine.go` | `Engine`, `ruleState`, `currentRules`, `RefreshNewClasses`, `rebuildRules`, `Get`, `NewTemplate`, `WithTimeout` | Runtime API, atomic rule snapshot, and store query entry point with metrics. |
| `pkg/engine/stores.go` | `storeHolder.{Get, Ensure, ensureLH}`, `storeHolders.{Get, Add, Configs, Ensure}` | Per-config lazy store. Template expansion of the config. Retry gating. Multi-store fan-out. |
| `pkg/engine/template_funcs.go` | `Engine.TemplateFuncs` | Engine-level template functions. |
| `pkg/engine/metrics.go` | `metricStoreQueries`, `metricStoreQueryDuration` | Store-get metrics, with precomputed attributes per domain/status. |

## Data Flow

**Construction** (from `cmd/korrel8r/main.go`):
```
engine.Build()
  .Domains(domains.All..., mock)   // registers domain, creates storeHolders, merges domain TemplateFuncs
  .Config(configs)                 // StoreConfigs(...) → wrap+Add+Ensure (logs failures); collects named templates; Tuning
  .RuleFactory(quickrules.Rules)
  .StatusRuleFactory(quickrules.StatusRules)
  .SearchGuard(memoryGuard)
  .Engine()                        // buildTemplateBase → detect GrowingDomains → rebuildRules → publish ruleState
```

**Rule build** (`buildRules`): clone `templateBase` → for each config rule, resolve the start/goal `ClassSpec`s to classes (missing classes go to `MissingClasses`) → `rules.NewTemplateRule` on `base.New(name)` → append. Then call each `ruleFactory(e.domains)` → `addRules` (checks for duplicate names and unknown domains) → status rules indexed by `class.String()` → `newRuleState`. That builds `graph.NewData(rules...)` and precomputes the per-class and per-rule metric attributes.

**Query** (`Engine.Get`): `constraint.Default()` → `storeHolders[domain].Get` → for each `storeHolder`: `ensureLH` (create if nil and the retry interval has passed) → unlock → `store.Get` → relock → on error, close and reset the store and set `retryAfter`. The result succeeds if any holder succeeded.

**Refresh**: `currentRules()` calls `RefreshNewClasses()`, which compares the sum of `GrowingDomain.ClassVersion()` with `classVersion`. If they differ, it takes the mutex, double-checks, and calls `rebuildRules`.

## Key Abstractions

- **Immutable snapshot + atomic pointer.** `ruleState` (rules, byName, `graph.Data`, metric attrs, statuses) is never mutated after it is published. A search loads `GraphData()` once and uses it throughout, so a concurrent rebuild cannot affect it.
- **Rule factories instead of rule lists.** Compiled rules are produced by `func(*korrel8r.Domains) []korrel8r.Rule`, so they can be re-resolved when domains grow. Config rules are re-resolved from the stored `configs` for the same reason.
- **Template base cloned per rebuild.** Rule templates are associated with a clone of `templateBase`, so a rebuild never changes templates in use by a running search.
- **storeHolder** wraps either a ready `korrel8r.Store` (`Original == nil`, never recreated) or a `config.Store` (recreated on demand). Config values are re-expanded as templates on every creation.

## Integration Points

| Consumer | Provider | Mechanism |
|---|---|---|
| `traverse` | `Engine.GraphData`, `Get`, `StatusRulesFor`, `RegisterSearch`, `ClassMetricAttrs` | Direct calls. |
| `rest` | `Engine.Query`, `Classes`, `Domain`, `Get`, `StoreConfigsFor` | Through `session.Engine`. |
| `session` | engine factory closure | `NewTokenReviewManager(…, factory)` builds one engine per user. |
| k8s domain | `GrowingDomain.ClassVersion` | CRD watch bumps the version, and the engine polls it lazily. |
| `memory.Guard` | `SearchGuard.Register` | The engine forwards registrations from traversals. |

## Implementation Notes

- `Builder.Engine()` always stores a non-nil `ruleState`, even on error, and then resets the builder with `*b = *Build()`.
- A failed rebuild records the new class version anyway, so the same bad state is not rebuilt on every call. It is retried only after more classes are added.
- `storeHolder.Get` releases its mutex around the store call. After relocking it resets the store only if `s.Store` is still the instance that failed, because another goroutine may have replaced it.
- `storeHolders.Add` ignores configs that are `DeepEqual` to an existing one.
- `StoreFor` returns nil when there are no stores, but `Get` returns the error "no stores found for domain X".
- `Builder.GetDomains` panics if it is called before any domain is added.
- `LastErr` and `ErrCount` on a holder are never reset, so `GET /domains` keeps showing the last error after recovery (KI-2).
- Every session builds its own engine. Engine construction cost, including k8s discovery and store `Ensure`, is paid once per user session.
