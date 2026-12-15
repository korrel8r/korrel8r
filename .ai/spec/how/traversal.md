# Traversal

How `pkg/engine/traverse` runs neighborhood and goal searches concurrently over the immutable rule graph, and produces a result `graph.Graph`.

## Module Map

| File | Key Symbols | Responsibility |
|---|---|---|
| `pkg/engine/traverse/traverse.go` | `Neighbors`, `Goals`, `Start`, `LimitError` | Public entry points. Each registers with the memory guard (`guardSearch`). |
| | `neighborScope`, `goalScope` | Choose the in-scope line IDs: BFS by depth, or Yen k-shortest paths with a cost slack of 1. |
| | `prepareRouting`, `nodeRouting` | Immutable per-node routing: rules plus scoped outgoing lines sorted by goal. |
| | `traverser`, `nodeState`, `workQueue` | Mutable per-search state: lazy nodes, unbounded FIFO, dedup set, budgets. |
| | `run`, `handleQuery`, `applyRules`, `dedupAndSend`, `addObject`, `isDuplicate`, `scopedLine`, `buildGraph` | Worker loop and graph assembly. |
| `pkg/engine/traverse/neighbor_cache.go` | `neighborRoutings.get` | Caches neighbor routing per (engine, `graph.Data`, start class, depth). |
| `pkg/engine/traverse/metrics.go` | `metricRules`, `metricQueries`, `metricLimitExceeded`, ... | Traversal metrics. |
| `pkg/graph/data.go`, `topology.go`, `view.go` | `Data`, `NodeID`, `EachLineIDFrom`, `Endpoints`, `RuleForLine`, `View` | Compact adjacency (offset arrays) over the rule graph, and a Gonum view for path algorithms. |
| `pkg/graph/graph.go`, `node.go`, `line.go`, `queries.go` | `Graph`, `Node`, `Line`, `Queries.Set/AddStatuses`, `RemoveEmptyGoalPaths` | The per-search result graph. |

## Data Flow

```
Neighbors/Goals
  guardSearch(ctx)                 // WithCancelCause; guard cancel → LimitError{memoryPressure}
  data := e.GraphData()            // snapshot for the whole search
  scope lines → routing (cached for neighbors)
  traverser.run(start):
    start GOMAXPROCS workers: loop work.get() → handleQuery
    wg.Add(1) sentinel
    add start.Objects to start node (addObject, budget-checked)
    dedupAndSend(start.Queries, lineID=-1, depth=0)
    applyRules(start node, depth 1)
    wg.Done sentinel; wg.Wait; work.close; workers exit
    buildGraph(); pick error cause: ctx cause > start query error > limitErr
    LimitError → g.Truncation (and return it as err)
    deadline exceeded → g.Truncation {timeout, 0}, no error
    else if queryLimitMark set → g.Truncation {queryLimit, N} (search continues)

handleQuery(ql):
  node := getOrCreateNodeState(goal class)
  skip if node already over queryLimit (record queryLimit truncation mark)
  engine.Get → local slice
  record first start-query error (lineID == -1)
  lock node: addObject each (stop on budget), Queries.Set(query, newCount)
  if lineID ≥ 0: initLine(lineID).Queries.Set
  status rules over the new objects → Queries.AddStatuses
  applyRules(node, depth+1)

applyRules(node):
  snapshot objects[processed:], advance processed under lock
  for each object × routing.rules: r.Apply → for each query: scopedLine(node, goal, rule) ≥ 0 → dedupAndSend
```

`dedupAndSend` drops a query when:
- `depth > maxDepth`;
- the context is done or the search has stopped;
- the query is a duplicate (counted in `traverse.duplicate_queries`);
- the `totalQueryLimit` is reached (which triggers `exceed`).

Otherwise it calls `wg.Add(1)` and queues the query.

## Key Abstractions

- **Data vs Graph separation.** `graph.Data` is immutable and shared. It holds integer node IDs (classes) and line IDs, one per (start, goal, rule). Mutable `Node`/`Line` objects are created lazily by each search, and are transferred into the returned `Graph` without copying.
- **Routing is immutable and cacheable.** `nodeRouting` holds only class, rules, scoped line IDs and metric attrs. Neighbor routing is cached and shared between searches. Goal routing is built for each search.
- **Unbounded work queue.** `put` never blocks, so workers that produce work can't deadlock against a full channel. Completion is tracked with a `sync.WaitGroup` plus a priming sentinel.
- **Exactly-once rule application.** `nodeState.processed` is advanced under the node mutex before rules are applied outside it. Concurrent callers each take a disjoint slice of objects.
- **Budgets.** `addObject` takes `budgetMu` only when a `totalLimit` is set. `exceed` uses `sync.Once` to record the first `LimitError` and set `stopped`.

## Integration Points

| Consumer | Provider | Mechanism |
|---|---|---|
| `rest` (`GraphNeighbors`, `goals`) | `traverse.Neighbors/Goals` | Direct call. `checkTraversal` maps a `LimitError` to 200 plus headers. |
| `cmd/korrel8r/get.go` | `traverse.Neighbors/Goals` | Direct call. `mustTraverse` ignores `LimitError`. |
| `traverse` | `engine.Engine` | `GraphData`, `Get`, `StatusRulesFor`, `RegisterSearch`, `MemoryPressureLimitValue`, `Tuning`. |
| `traverse` | `memory.Guard` | Through `Engine.RegisterSearch`. The cancel function sets the context cause. |

## Implementation Notes

- A search with a `LimitError` returns **both** a graph and the error. Callers must treat `LimitError` as success.
- `Goals` calls `RemoveEmptyGoalPaths` even when there is an error, so partial results are pruned too.
- `scopedLine` binary-searches the goal group, then scans in reverse within it ("last scoped line wins"). This keeps line attribution stable when duplicate (start, goal, rule) lines exist.
- `queryLimit` is enforced by `nodeState.tryStartQuery`, which increments `nodeState.queriesStarted` under the node lock **before** the query runs. The cap is strict, because workers cannot all pass the check before any of them has recorded a query. Failed and empty queries are counted too.
- `newTraverserWithRouting` calls `Constraint.Default()` once before any worker starts. `Default` writes into the constraint, so calling it first in concurrent `engine.Get` calls was a data race. It also means every query in a search shares one time window and the default query limit of 10.
- The result list slice header captured under the lock is safe to read after unlock, because `Result` only appends.
- `buildGraph` sorts line IDs so result insertion order does not depend on goroutine scheduling.
- Memory notes and measurement scripts: `doc/dev/traversal-memory.md`, `hack/profile-traversal*`, `hack/benchmark-traverse`.
