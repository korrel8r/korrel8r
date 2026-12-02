# Korrel8r Architecture

This document is a human-oriented tour of how korrel8r is built. For usage, see the [User Guide](https://korrel8r.github.io/korrel8r). For contributor workflow, see [DEVELOPER.md](DEVELOPER.md). Precise behavioral specs for AI agents live in [`.ai/spec/`](.ai/spec/README.md).

## What korrel8r does

Troubleshooting a Kubernetes workload means jumping between very different data sources. You look at the Deployment in the API server, its Pods, their logs in Loki, metrics in Prometheus, firing alerts in Alertmanager, traces in Tempo, and network flows in NetObserv. Each source has its own query language, and the links between them (labels, names, namespaces, trace IDs) live in people's heads.

Korrel8r writes those links down as **rules** and follows them automatically. You give it a starting point, such as "this alert" or "this Deployment". It applies every rule that can start from that kind of object, runs the generated queries against the right back ends, and repeats. It returns a **graph** of related data: which classes of data were found, how many objects each has, the exact queries to fetch them, and which rules connected them.

## Core model

Everything is expressed through a handful of interfaces in `pkg/korrel8r`:

```mermaid
classDiagram
    direction LR
    class Domain { Name(); Classes(); Query(string); Store(config) }
    class Class { Domain(); Name(); Unmarshal(json) }
    class Query { Class(); Data(); String() }
    class Store { Get(ctx, Query, Constraint, Appender) }
    class Rule { Name(); Start() []Class; Goal() []Class; Apply(Object) []Query }
    Domain "1" --> "*" Class
    Domain "1" ..> "*" Store : creates
    Query --> Class
    Store ..> Query : executes
    Rule --> Class : start / goal
    Rule ..> Query : generates
```

- A **domain** is one kind of data, with its own query language and store type. The built-in domains are k8s, log, metric, alert, trace, netflow and incident.
- A **class** is a schema within a domain (`k8s:Pod`, `log:application`). Classes are the nodes of the rule graph.
- A **query** is always written `DOMAIN:CLASS:SELECTOR`, for example `k8s:Pod:{"namespace":"x","name":"y"}`. The selector is in the domain's native language: JSON, PromQL, LogQL or TraceQL.
- A **rule** turns one object into queries for related objects, possibly in another domain.

Adding a domain takes Go code. Adding a rule does not: built-in rules are compiled for speed and type safety, but users can add rules in YAML.

## Component overview

```mermaid
flowchart TB
    subgraph Clients
        UI[OpenShift console<br/>troubleshooting panel]
        Agent[AI agent]
        CLI[korrel8r CLI]
        Lib[Go library user]
    end

    subgraph korrel8r["korrel8r process"]
        direction TB
        MW[Session & auth middleware<br/>TokenReview → username]
        REST[REST API<br/>/api/v1alpha1]
        MCP[MCP server<br/>/mcp or stdio]
        subgraph Session["Per-user session"]
            Engine[Engine<br/>domains · stores · rule-graph snapshot]
            Trav[Traverser<br/>concurrent graph search]
            Console[Console bridge]
        end
        Guard[Memory-pressure guard]
        Metrics["/metrics"]
    end

    subgraph Backends["Cluster back ends"]
        K8s[(Kubernetes API)]
        Prom[(Prometheus / Thanos)]
        AM[(Alertmanager)]
        Loki[(LokiStack)]
        Tempo[(TempoStack)]
    end

    UI -->|HTTPS + bearer token| MW
    Agent -->|MCP + bearer token| MW
    MW --> REST
    MW --> MCP
    MCP -->|in-process REST client| REST
    REST --> Engine
    REST --> Trav
    REST <--> Console
    CLI --> Engine
    CLI --> Trav
    Lib --> Engine
    Trav --> Engine
    Guard -. cancels .-> Trav
    Engine -->|caller's token| K8s & Prom & AM & Loki & Tempo
```

Some points worth noticing:

- **MCP is layered on REST.** The MCP server is literally a REST client. In-process, it calls the REST handler directly without a network hop. There is only one implementation of every operation, so an agent and the console always see the same behavior. It also means `pkg/mcp` can be embedded elsewhere without pulling in Kubernetes dependencies.
- **Each user gets an engine.** Requests are authenticated by resolving the bearer token to a username with a Kubernetes TokenReview. Each username gets its own session and engine. A browser and an AI agent logged in as the same user share a session, which is how the agent can see and steer the console.
- **Korrel8r has no permissions of its own.** The caller's token is forwarded to every back end, so users see exactly what their RBAC allows. For OpenShift monitoring, korrel8r checks the caller's access and picks either the cluster-wide port or the namespace-tenancy port.

## How a search runs

```mermaid
sequenceDiagram
    participant C as Client
    participant R as REST handler
    participant T as Traverser
    participant E as Engine
    participant S as Stores

    C->>R: POST /graphs/neighbors {start, depth}
    R->>E: parse start queries / objects
    R->>T: Neighbors(start, depth)
    T->>E: GraphData() (immutable snapshot)
    Note over T: compute scope: lines within depth<br/>(or shortest paths to goals)
    loop worker pool, until no work left
        T->>E: Get(query)
        E->>S: fan out to all stores for the domain
        S-->>E: objects
        E-->>T: objects
        Note over T: dedupe objects, apply each rule once per object,<br/>dedupe generated queries, enqueue
    end
    T-->>R: result graph (+ truncation if limited)
    R-->>C: 200 {nodes, edges, truncation?}
```

The rule graph is held as an immutable snapshot: compact integer IDs for classes and for each (start, goal, rule) line. A search reads the snapshot once and keeps all of its mutable state (result nodes, query counts, dedup sets) to itself. That makes concurrent searches safe. It also means rules can be rebuilt in the background while searches run.

Two search shapes are supported:

- **Neighborhood**: follow every rule outward for N hops. Good for "what's related to this?".
- **Goal**: follow only the shortest (and nearly shortest) paths to the requested classes. Good for "find the logs for this alert".

## Keeping searches bounded

A wide neighborhood search over a busy cluster can find a lot of data. Korrel8r uses layered limits:

```mermaid
flowchart LR
    A[per query<br/>limit] --> B[per class<br/>queryLimit, default 10]
    B --> C[per traversal<br/>totalLimit / totalQueryLimit]
    C --> D[per process<br/>memory-pressure guard]
    D --> E[per request<br/>requestTimeout]
```

When a traversal budget runs out, or the memory guard fires, the search stops early and returns a **successful partial graph** with a `truncation` marker. It does not return an error. A partial answer is more useful than none, and a cancelled search is much better than an OOM-killed pod that drops every user's session.

## Rules

```mermaid
flowchart LR
    Q[pkg/rules/quickrules/*.qtpl<br/>compiled, type-checked] --> RB
    Y[YAML config rules<br/>Go text/template] --> RB
    RB[Rule builder<br/>resolve classes · check names] --> G[(Immutable rule graph)]
    CRD[k8s CRD watch<br/>new classes] -. triggers rebuild .-> RB
```

Built-in rules are written in [quicktemplate](https://github.com/valyala/quicktemplate) and compiled into the binary. Each rule's name, start and goal are a YAML annotation in the same source file. Users can still add YAML rules at runtime. Both kinds use the same metadata schema and semantics: blank output, or a panic, means "this rule doesn't apply to this object".

The Kubernetes domain watches CustomResourceDefinitions. When new CRDs appear, new classes are added, and the rule graph is rebuilt on the next search. Rules that mention operator resources then start working without a restart.

## Deployment

```mermaid
flowchart LR
    subgraph OpenShift
        subgraph ns[korrel8r namespace]
            K[korrel8r web --https]
        end
        CP[Console plugin] -->|/api/v1alpha1, /console| K
        K -->|svc URLs + service CA| Mon[openshift-monitoring]
        K --> Log[openshift-logging]
        K --> Net[netobserv]
        K --> Tr[openshift-tracing]
        K --> API[kube-apiserver]
    end
    Dev[Developer laptop<br/>korrel8r CLI / mcp] -->|routes, user's kubeconfig| OpenShift
```

- **In cluster** (`etc/korrel8r/openshift-svc.yaml`): service URLs, the service CA, HTTPS, per-user sessions, a 1-minute request timeout and a 5-minute session timeout. The Cluster Observability Operator normally deploys it.
- **Out of cluster** (`etc/korrel8r/openshift-route.yaml`): store hosts are discovered from OpenShift Routes using template functions. Logs can be read directly from the API server when there is no log store.
- **Embedded**: `engine.Build()...Engine()` plus `traverse.Neighbors/Goals` from Go.

## Key decisions

- **Compiled built-in rules** (2026): faster and type-checked. YAML rules remain available for users. See [decision 0001](.ai/spec/decisions/0001-compiled-quickrules.md).
- **MCP over REST, with separate `pkg/api` and `pkg/mcp` modules** (2026): one implementation of every operation, and an MCP package that can be embedded. See [0002](.ai/spec/decisions/0002-mcp-as-rest-client.md).
- **Delegated authorization with per-user sessions**: no permission model of its own, and the caller's token is forwarded. See [0003](.ai/spec/decisions/0003-per-user-sessions-delegated-authz.md).
- **Partial results instead of failures under limits**: see [0004](.ai/spec/decisions/0004-truncation-as-partial-success.md).
- **Go workspace for multi-module development**: see [0005](.ai/spec/decisions/0005-go-workspace.md).

## Where to look in the code

| Area | Package |
|---|---|
| Core interfaces | `pkg/korrel8r` |
| Domains | `pkg/domains/*` |
| Engine and store management | `pkg/engine` |
| Graph search | `pkg/engine/traverse`, `pkg/graph` |
| Rules | `pkg/rules`, `pkg/rules/quickrules` |
| Configuration | `pkg/config`, `etc/korrel8r` |
| REST / MCP / sessions | `pkg/rest`, `pkg/api`, `pkg/mcp`, `pkg/session`, `pkg/tokenreview` |
| Memory guard | `pkg/memory` |
| CLI and server wiring | `cmd/korrel8r` |
