# 0004. Traversal limits return partial graphs, not errors

- **Status:** Accepted
- **Date:** 2026-09-18 (budgets), 2026-09-23 (memory pressure)
- **References:** commits e1c47531 "feat: traversal budgets to limit total objects and queries", 9a918d74 "feat: cancel searches under memory pressure, fixes #466"; `doc/dev/traversal-memory.md`

## Context
Neighborhood searches over wide rule graphs can retain very large numbers of objects and can exhaust container memory. Failing the request outright gives the user nothing. Not limiting searches risks an OOM kill that affects every session.

## Decision
- Add traversal-wide budgets: `totalLimit` (objects) and `totalQueryLimit` (queries). A server tuning value caps the request value.
- Add a process-wide memory-pressure guard that cancels active searches, with hysteresis.
- Both outcomes return a **successful** partial graph with `truncation {condition, limit}`. REST also sets `X-Korrel8r-Truncated*` headers. Internally this is a `traverse.LimitError` returned together with the graph.
- Sizing heuristics come from measurement (`doc/dev/traversal-memory.md`).

## Consequences
- Clients must check `truncation` to know whether a result is complete.
- Every caller of `traverse.Neighbors`/`Goals` must treat a `LimitError` as success (`checkTraversal`, `mustTraverse`).
- The memory guard is only effective when a memory limit can be found (cgroup, `GOMEMLIMIT`, or `tuning.memoryLimit`).
