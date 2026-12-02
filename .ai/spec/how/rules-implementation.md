# Rules Implementation

How template rules, compiled quickrules and status rules are implemented, generated and loaded. The authoritative guide for writing quickrules is `pkg/rules/quickrules/doc.go`, and this file does not repeat it.

## Module Map

| File | Key Symbols | Responsibility |
|---|---|---|
| `pkg/rules/rules.go` | `NewTemplateRule`, `templateRule.Apply`, `parseQueries` | `text/template` rule. Adds a `currentRule` func, recovers panics, and parses output lines through `Domains.Query`. |
| `pkg/rules/quick.go` | `NewQuickRule`, `QuickApplyFunc`, `quickRule.Apply` | Compiled rule. Calls the generated `Stream<Name>(qw, start)` with pooled buffers and recovers panics. |
| `pkg/rules/helpers.go` | `Fail`, `Require`, `RequireAll`, `Empty`, `Default`, `ToJSON` | Helpers shared by both rule types. They panic to mean "rule does not apply". |
| `pkg/rules/missing.go` | `MissingClasses.{Add, DropRule, DropStatusRule, Log}` | Aggregated report of unknown classes and dropped rules. |
| `pkg/rules/quickrules/*.qtpl` | `{% func Name(o interface{}) %}` plus a YAML annotation | **Sources.** One file per start domain: alert, incident, k8s, kubevirt, log, metric, netflow, trace. |
| `pkg/rules/quickrules/*.qtpl.go` | `StreamName` | **Generated** by `go tool qtc` (`//go:generate` in `quickrules.go`). |
| `pkg/rules/quickrules/applyfuncs.go` | `applyFuncs` | **Generated** by `hack/gen-applyfuncs.sh`: a name → `StreamName` map. |
| `pkg/rules/quickrules/quickrules.go` | `Rules`, `parseRuleAnnotations`, `newRule`, `ruleSpec` | Reads the embedded `*.qtpl` sources at runtime, parses annotations, resolves classes, and builds rules. |
| `pkg/rules/quickrules/status.go` | `StatusRules`, `compiledStatus` | Built-in status rules written as Go functions, using k8s health, alert and log helpers. |
| `pkg/rules/quickrules/helpers.go`, `k8s_helpers.go` | | Helpers for use inside templates (k8s owner refs, selectors, ...). |
| `pkg/status/rule.go` | `status.Rule`, `New`, `templateStatus` | Config status rules from a template. Output lines become labels. |
| `pkg/engine/template_funcs.go` | `TemplateFuncs` | `query`, `require`, `requireAll`, `k8sRouteHost`. Domain funcs are merged in by `Builder.Domains`. |
| `etc/korrel8r/rules/_samples/*.yaml` | | Historical YAML forms of rules that are now quickrules. Not loaded. |

## Data Flow

**Quickrule load** (inside `engine.buildRules`, via the `RuleFactory`):
```
quickrules.Rules(domains)
  for each embedded *.qtpl: parseRuleAnnotations → []ruleSpec (YAML between template tags)
    verify name == {% func %} name, uniqueness, domains present
    newRule: resolve classes (missing → MissingClasses), look up applyFuncs[name]
      → rules.NewQuickRule(name, start, goal, apply, domains)
  missing.Log
```

**Apply** (both kinds): render to a buffer → split on newlines → trim → `domains.Query(line)` for each non-blank line → `[]Query`. A panic or parse error becomes an `error`. The traverser logs it at V(4) and continues.

**Generation**: `make generate` → `go generate` (qtc) → `hack/gen-applyfuncs.sh pkg/rules/quickrules > applyfuncs.go`.

## Key Abstractions

- **The annotation is the registry.** Rule metadata lives next to its template in the `.qtpl` source, and is read from the embedded files at runtime. There is no hand-maintained list. `applyfuncs.go` links names to generated functions.
- **Panic means "does not apply".** Templates don't check for errors defensively. A type-assertion failure, a nil dereference, or `Require`/`Fail` all abort that one application.
- **Same metadata schema** for quickrules and config rules (`config.ClassSpec`), so either kind can be migrated to the other.

## Integration Points

| Consumer | Provider | Mechanism |
|---|---|---|
| `engine.Builder` | `quickrules.Rules`, `quickrules.StatusRules` | `RuleFactory`/`StatusRuleFactory`, re-invoked on class growth. |
| `engine.ruleBuilder` | `rules.NewTemplateRule`, `status.New` | Config rules and status rules on a cloned template base. |
| `traverse` | `korrel8r.Rule.Apply`, `status.Rule.Apply` | Called per object. |
| `korrel8r rules` CLI | `Engine.Rules` | Listing and GraphViz output. |

## Implementation Notes

- Unresolvable classes are handled the same way for quickrules and config rules: they go into the `MissingClasses` report, and a rule left with no start or goal classes is dropped. One difference: an **unknown domain** in a quickrule is reported as missing (`domain:*`), but in a config rule it is a fatal build error (KI-4). A quickrule with no `applyFuncs` entry is skipped with a V(1) log message.
- An annotation error, or a name that doesn't match its function, **panics** at load time. Such errors are build bugs, and tests catch them.
- `{%= x %}` HTML-escapes its output. Use `{%q= x %}` to JSON-quote values inside query selectors.
- Tests: `pkg/rules/quickrules/*_test.go` are table-driven per start domain. `rules_test.go` checks the rule set as a whole, and `bench_test.go` holds the benchmarks.
