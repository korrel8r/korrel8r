# Glossary

| Term | Meaning |
|---|---|
| **Domain** | One kind of signal or resource, with its own object schema, query language and store type. Examples: `k8s`, `log`, `metric`, `alert`, `trace`, `netflow`, `incident`. |
| **Class** | A subset of a domain's objects that share a schema. Written `DOMAIN:CLASS`, for example `k8s:Pod`, `log:application`. A node in the rule graph. |
| **Object** | One signal instance (a pod, a log record, a metric series, a span...). Any JSON-marshalable value. |
| **Query** | `DOMAIN:CLASS:SELECTOR`. Selects objects of one class from a store. The selector syntax is domain-specific (JSON, PromQL, LogQL, TraceQL, ...). |
| **Selector** | The DATA part of a query, after the second `:`. |
| **Store** | A client for a back end that executes queries for one domain (the Kubernetes API, Prometheus, Loki/LokiStack, Alertmanager, Tempo). Several stores per domain are allowed. |
| **Store config** | A string map in `stores:` with a required `domain` key. Values are templates. |
| **Rule** | A named relationship from start classes (one domain) to goal classes (one domain). Applying it to a start object yields goal queries. |
| **Quickrule** | A rule compiled into the binary from a quicktemplate `.qtpl` source. All built-in rules are quickrules. |
| **Configuration rule / template rule** | A rule defined in YAML with a Go `text/template` query template, loaded at runtime. |
| **Status rule** | A rule that renders status labels from an object. The labels are counted per query on graph nodes. |
| **Alias** | A configuration shorthand naming a group of classes in one domain, usable in rule class lists. |
| **Rule graph** | The directed multigraph of all rules: class nodes, and one **line** per (start class, goal class, rule). Stored immutably as `graph.Data`. |
| **Line** | One (start class, goal class, rule) arc in the rule graph. Parallel lines between the same two classes form an **edge**. |
| **Edge** | All lines between one start class and one goal class. The REST graph reports edges, with optional per-rule detail. |
| **Neighborhood search** (neighbors) | A search that follows all rules out to N hops from the start class. |
| **Goal search** (goals) | A search that follows only the shortest and near-shortest paths from the start class to the given goal classes. |
| **Start** | The search input: a class, queries, and/or serialized objects, plus a constraint. |
| **Constraint** | Per-request bounds: `limit`, `queryLimit`, `totalLimit`, `totalQueryLimit`, `start`/`end`. |
| **Truncation** | Metadata on a partial graph, giving the exhausted condition (`totalLimit`, `totalQueryLimit`, `memoryPressure`) and its limit. |
| **Memory-pressure guard** | A process-wide monitor that cancels active searches when memory crosses `memoryPressureLimit`, and clears below `memoryPressureReset`. |
| **Growing domain** | A domain that can add classes at runtime (k8s, through CRD watch). This triggers rule-graph rebuilds. |
| **Session** | Per-user server state (engine, store connections, console state), keyed by the TokenReview username. |
| **Console** | The user's OpenShift web console and its troubleshooting panel. The console bridge (`/console`, `/console/events`, `get_console`, `show_in_console`) lets an AI agent read and steer what the console shows. |
| **Tenancy port** | The OpenShift monitoring namespace-scoped proxy port (9092), used for callers without cluster-wide monitoring access. |
| **ViaQ / OTEL** | Two log attribute naming schemes (`kubernetes_namespace_name` vs `k8s_namespace_name`). ViaQ logs have JSON bodies with pod labels in the body. OTEL logs have pod labels as structured metadata. A migrating store can have both. |
| **Engine** | `engine.Engine`: holds domains, stores, templates and the current rule-graph snapshot, and executes queries. |
| **Traverser** | Per-search worker state in `pkg/engine/traverse`. |
