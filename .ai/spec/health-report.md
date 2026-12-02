# Spec health report

Last evaluated: 2026-02-27
Trigger: structural evaluation (on request)
Layout: software (.ai/spec/)

## Stale

none

- All 7 `[PLANNED: ...]` markers reference existing targets (`doc/dev/known-issues.md` KI-1..KI-6, GitHub #584).
- Sampled how/ module-map symbols (`AssertDomainTypes`, `buildGraph`, `applyRules`, `apiMux`, `BindTool`, `CanAccessPrometheusAPI`, `CgroupSampler`, `ClassVersion`, `config.Store`, `ConsoleEvents`, `applyFuncs`, `checkTraversal`, `ContextToken`) all exist at the stated locations, including `internal/pkg/prometheus/`.
- Specs were created in the most recent commit (`ba9a44bf`), so no code-drift-since-spec staleness is possible yet.

## Missing

none

- All 10 what/ files cover the scope declared in `.ai/spec/README.md` (memory-pressure guard and self-metrics are covered in `what/system-overview.md` + `what/configuration.md` rather than a dedicated file — acceptable, not a gap).
- `decisions/` exists with 5 ADRs and a README.
- `ARCHITECTURE.md` exists at the repo root.
- No `constraints.md` exists; cross-cutting constraints live in each what/ file's Constraints section. Currently fine (no obvious duplication), but revisit if the same constraint starts appearing in multiple files.

## Lifecycle

none

- Rule numbering is sequential with no unexplained gaps in any what/ file.
- No `[DONE: ...]` markers to clean up.
- No struck-through planned-changes entries.
- All `[PLANNED]` markers carry ticket references.

## Structural concerns

none significant

- how/ files contain a few "must" statements (e.g. `how/traversal.md`: LimitError must be treated as success; `how/server-stack.md`: tokenreview must succeed). These read as gotchas about existing code rather than behavioral rules; behavior is specified in the corresponding what/ files. No action needed unless they drift into prescribing behavior.

## Findability issues

none

- `README.md` Quick Start table maps tasks to spec files and matches the actual file set.

## No issues

Checked and found current: PLANNED/DONE markers, rule numbering, how/ module-map symbols (sampled 13 of ~60+), decisions/ and known-issues cross-references, ARCHITECTURE.md and README.md scaffolding, spec/code git activity ordering.
