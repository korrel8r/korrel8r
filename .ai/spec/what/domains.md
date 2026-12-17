# Built-in Domains

Contracts for the domains built into korrel8r: their classes, query selectors, and store configuration. The full user documentation for each domain is its package comment. That comment is rendered to `pkg/domains/<d>/doc.md` and `doc/content/docs/reference/domains/<d>.md` (generated: edit `doc.go`), and the `help` REST/MCP operation serves it at runtime. This file records only the behavior the rest of the system relies on.

## Behavioral Rules

### General

1. Every built-in domain's description MUST document its classes, object representation, query selector syntax with examples, and store configuration keys. The description is what AI agents read through `help`.
2. Any store may set `certificateAuthority` to the path of a PEM CA file used to verify that store's TLS certificate. Without it, the ambient cluster CA configuration is used.
3. Any store may set `mockData` to the path of a file or directory. The store then serves mock data instead of connecting to a back end. This is for tests and demos.
4. Stores that call cluster-hosted HTTP services forward the caller's bearer token (`what/sessions-and-security.md`).

### k8s: Kubernetes resources

5. Class names have the form `k8s:KIND[.VERSION][.GROUP]`. A missing VERSION means `v1`. A missing GROUP means the core group. Examples: `k8s:Pod`, `k8s:Deployment.apps`, `k8s:Route.v1.route.openshift.io`.
6. Selector: a JSON object with optional `namespace`, `name`, `labels` (a label-selector map) and `fields` (a field-selector map).
7. Objects are maps that use the Kubernetes JSON field names. `metadata.managedFields` is removed from every returned object.
8. Classes are discovered from the API server. k8s is a growing domain: it watches CustomResourceDefinitions and adds classes when CRDs appear. A failed watch is retried with exponential back-off, from 5 seconds up to 5 minutes. Adding classes triggers a rule rebuild (`what/rules.md` rule 14).
9. Store configuration: `domain: k8s`, with no other keys required. It connects to the current kubeconfig or in-cluster credentials.
10. Deploying with CRD watch requires RBAC to list and watch `customresourcedefinitions` (`make deploy` grants it).

### log: application, infrastructure and audit logs

11. Classes: `log:application`, `log:infrastructure`, `log:audit`.
12. Selector: either a **container selector** (the k8s selector plus an optional `containers` array), or a LogQL expression. A LogQL selector works only against a Loki store.
13. Store keys: `lokiStack` (a LokiStack gateway URL), `loki` (a plain Loki URL), and `direct` (a boolean, which reads container logs from the Kubernetes API). At least one of them is required.
14. When both are configured, stored logs are tried first, and direct API access is used if the stored-log get fails. Raw LogQL queries are passed through unmodified. A container selector query is translated to LogQL by the Loki store at execution time, with the label format detected from the Loki labels API (cached per tenant, TTL minutes): ViaQ if only `kubernetes_namespace_name` is present, OTEL if only `k8s_namespace_name` is present, Both if both are present (for example a migrating LokiStack that adds OTEL stream labels to ViaQ-format logs), and ViaQ if neither is present or detection fails. Stream labels are `k8s_*` for OTEL and Both, `kubernetes_*` for ViaQ. Pod labels are matched as `|json|kubernetes_labels_<key>` for ViaQ, as structured metadata `|k8s_pod_labels_<key>` with no parser for OTEL, and as `|json|k8s_pod_labels_<key>="v" or kubernetes_labels_<key>="v"` for Both (unparenthesized: the LokiStack gateway LogQL parser rejects parentheses around label filters). No query is expanded into several queries, and the k8s API is not used on the Loki path. [DONE: #584]
15. Objects are flat string maps. Attribute names are restricted to `[A-Za-z0-9_:]`, and other characters become `_`. JSON bodies are flattened. Special attributes are `body`, `timestamp` and `observed_timestamp`. Direct logs carry both the ViaQ and the OTEL attribute names. Stored logs are returned in whichever format was stored.

### metric: Prometheus time series

16. Class: `metric:metric`.
17. Selector: `PROMQL[?namespace=NS[&namespace=NS...]]`. Only series labels are used for correlation, never sample values. Series with no samples inside the time constraint are ignored.
18. Store keys: `metric` (the cluster-wide Prometheus/Thanos URL) and an optional `namespaced` URL (namespace tenancy). Queries with a `?namespace=` suffix go to `namespaced` if it is configured, and to `metric` otherwise.

### alert: Prometheus and Alertmanager alerts

19. Class: `alert:alert`.
20. Selector: a JSON object of label matchers, or an array of such objects, which matches any of them.
20a. Selector labels that are absent from an alert returned by the Prometheus rules API are ignored when matching. The rules API omits Prometheus external labels, which clients such as the console include in queries built from Alertmanager data. A label present on the alert must still match exactly. [DONE: COO-2875]
21. Store keys: `metrics` (Prometheus), `alertmanager`, and an optional `lokiRuler`. At least one of `metrics` or `alertmanager` is required. Log-based alerts need two calls: the Loki ruler supplies the rule definitions, and Alertmanager supplies the firing instances.
22. Templates access alert objects with **capitalized Go field names**.

### metric/alert access level

23. For Prometheus-backed stores, korrel8r issues a `SelfSubjectAccessReview` as the caller, for `get` on `prometheuses/api` named `k8s` in `openshift-monitoring`. If the caller has access, the configured cluster-wide endpoint is used. Otherwise the namespace-tenancy port `9092` is used and namespace query parameters are added. The result is cached per token for 10 minutes.
23a. For alert queries, the namespaces used for tenancy filtering (the `namespace` query parameter) are taken from each subquery's `namespace` label, or from `k8s_namespace_name` if there is no `namespace`. The value is sent as `?namespace=`, because the tenancy proxy does not understand OTEL label names. [DONE: #584]

### netflow: network flows

24. Class: `netflow:network`. Selector: LogQL over NetObserv flow records. Store keys: `lokiStack` or `loki`.

### trace: OpenTelemetry spans in Tempo

25. Class: `trace:span`. A trace is the set of spans that share a trace ID. There is no trace class.
26. Selector: a TraceQL expression, or a hexadecimal trace ID, which returns all spans of that trace.
27. Store key: `tempoStack` (a URL that includes the tenant path).

### incident: cluster-health-analyzer incidents

28. Class: `incident:incident`. Selector: `{"id": ...}` or `{"alertLabels": {...}}`. Store key: `metrics` (Prometheus).

### mock (testing only)

29. The `mock` domain is registered by the CLI for tests. Its classes and data come from a mock store configuration. It is not part of `domains.All`.

## Configuration Surface

| Domain | Store keys |
|---|---|
| k8s | (none) |
| log | `lokiStack`, `loki`, `direct` |
| metric | `metric`, `namespaced` |
| alert | `metrics`, `alertmanager`, `lokiRuler` |
| netflow | `lokiStack`, `loki` |
| trace | `tempoStack` |
| incident | `metrics` |
| any | `domain` (required), `certificateAuthority`, `mockData` |

Store values are Go templates, which are expanded each time the store is (re)created (`what/configuration.md` rule 9). Domain-specific template functions are listed in `doc/content/docs/reference/template-functions.md` (generated).

## Constraints

- The built-in OpenShift configurations assume default install locations and ports for OpenShift monitoring, logging, NetObserv and tracing. See `etc/korrel8r/*.yaml`.
- Port numbers 9091/9092/9093/9094 and the tenancy behavior are specific to OpenShift monitoring. Custom deployments may differ.

## Planned Changes

| Ticket | Summary |
|---|---|
| #154 | Trace domain: dynamic store location and tenant. |
| #584 | Full OTEL attribute support: log container selectors are translated by the Loki store to the ViaQ, OTEL or combined format detected in the store (pod labels matched as ViaQ body fields, OTEL structured metadata, or either), and log/alert/metric rules read OTEL names. PR #435 and follow-up. |
| #225 | Rule from a log's trace-id field to trace spans. Depends on #584. |
