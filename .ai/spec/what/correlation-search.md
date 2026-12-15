# Correlation Search

How korrel8r searches the rule graph from a start point and builds a result graph: the search modes, the start specification, the limits, truncation, and memory-pressure cancellation.

## Behavioral Rules

### Start

1. A start has a `class` and/or `queries`, plus optional serialized `objects` and an optional `constraint`.
2. If `class` is omitted, it is taken from the first query. Every query MUST have the start class. A mismatch is a 400 error.
3. `objects` require a class that can be resolved, either given explicitly or taken from a query. Objects are decoded with that class's `Unmarshal`.
4. A start with no class and no queries is an error: "no class provided to start graph traversal".
5. If a **start query** fails in the store, and the context was not canceled, the search returns an error naming the start query. This is distinct from returning an empty graph. Failures of non-start (generated) queries are not search errors.

### Search modes

6. **Neighborhood search** (`depth` N) follows every rule line reachable from the start class within N hops. A line is in scope only if it does not lead back toward the start: the depth of the line's goal class is not less than the depth of its start class. Depth 0 returns only the start node.
7. **Goal search** (`goals[]` of class names) follows only the lines on shortest and near-shortest paths from the start class to each goal class. Near-shortest means at most one hop longer than the shortest path. After the search, paths that do not end at a goal node with results are removed. That includes partial results.
8. An unknown start or goal class, or one that no rule touches, is an error: "class not found in graph".
9. The result graph contains only nodes with at least one result object, and only lines whose generated queries returned results. Edges that lead to empty nodes are omitted.

### Query execution

10. Each unique query is executed at most once per search. A duplicate query is counted but not re-executed.
11. A generated query whose class is not in the scoped graph is dropped.
12. Each result object has the rules of its class applied **exactly once**, even if it arrives through several queries.
13. Status rules run on each newly added object (`what/rules.md` rule 11).
14. The search runs concurrently. Result order within a node is the order of insertion. Graph construction is deterministic regardless of completion order.

### Limits

15. `constraint.limit` caps the objects returned per query (store-side).
16. `constraint.queryLimit` caps the queries executed per goal class. The default is unlimited. The cap is strict: a query is counted as started before it runs, so at most `queryLimit` queries are started per class, even with concurrent workers. Every started query counts, including queries that fail or return nothing. When the cap skips queries, the graph is marked `truncation: {condition: "queryLimit", limit: N}`; queries skipped this way are not executed, so results may be missing.
17. `totalLimit` and `totalQueryLimit` are traversal-wide budgets. The effective value is the request value capped by the server `tuning` value: `min(server, request)` when both are positive. Otherwise it is whichever one is positive, or unlimited.
18. `totalLimit` counts unique retained objects. Duplicates of objects already held do not use budget, even after the limit has been reached.
19. `totalQueryLimit` counts unique accepted queries, including those that returned nothing. The graph may therefore show fewer queries than the limit.
20. When a search stops early it returns a **successful partial graph** with `truncation: {condition: COND, limit: N}`. Conditions: `totalLimit` or `totalQueryLimit` when a traversal-wide budget is exhausted (the search stops scheduling new work), `queryLimit` when a per-class cap skipped queries (the search continues), `memoryPressure` (rule 22), and `timeout` (rule 21). The `limit` is the effective value of the exhausted budget, and zero for `timeout`.

### Timeouts and memory pressure

21. Searches honor the request context deadline (`tuning.requestTimeout` or the CLI `--timeout`). When the deadline is exceeded, the search stops and returns a **successful partial graph** with `truncation: {condition: "timeout", limit: 0}`, not an error. Client cancellation (without a deadline) is still an error.
22. A process-wide memory guard samples memory every 200ms. Under pressure it cancels every registered search. A canceled search returns a successful partial graph with `truncation.condition: "memoryPressure"`. While pressure persists, new searches are still admitted but canceled immediately. Pressure clears below the reset threshold (hysteresis).
23. Memory pressure is measured against the greater pressure of the cgroup limit and the Go runtime limit (`GOMEMLIMIT`), when each is finite. With an absolute `memoryLimit`, the guard compares the greater **usage** against that limit, and works even without a finite cgroup limit or `GOMEMLIMIT`. If no limit can be discovered, sampling fails and the guard does not trigger.
24. The truncation `limit` reported for memory pressure is `memoryLimit` when it is set, and `memoryPressureLimit` (a percentage) otherwise.

### Result format

25. Graph nodes report `class`, `count` (objects), and `queries[]` of `{query, count, statuses[]}`. Queries with zero results are omitted. Queries are sorted by descending count, then by query string. `results` (full objects) are included only when `options.results=true`.
26. Edges report `start` and `goal` class names. `rules[]` (rule name plus per-rule query counts) is included only when `options.rules=true`.

## Configuration Surface

- Request: `start.constraint.{limit, queryLimit, totalLimit, totalQueryLimit, start, end}`, plus `depth` (neighbors) or `goals` (goals), plus the graph options `rules` and `results`.
- Server: `tuning.{totalLimit, totalQueryLimit, memoryLimit, memoryPressureLimit, memoryPressureReset, requestTimeout}`.
- Sizing heuristic for total limits against a memory limit: `doc/content/docs/reference/configuration.md` ("Sizing the total limits"). Measurement procedure: `doc/dev/traversal-memory.md`.

## Constraints

- Truncation MUST be reported as success with metadata, never as an HTTP error. Clients depend on getting a partial graph.
- A search MUST NOT mutate the engine's shared rule graph snapshot. All mutable state is owned by the search.

## Planned Changes

| Ticket | Summary |
|---|---|
| #279 | Wildcard goal class names for `/lists/goals`. |
