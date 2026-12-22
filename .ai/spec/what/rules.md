# Rules

Rules express relationships between classes. A correlation rule maps a start object to goal queries. A status rule maps an object to status labels that annotate graph nodes. The set of rules defines the **rule graph**: one node per class, and one line per (start class, goal class, rule) combination.

## Behavioral Rules

### Correlation rule semantics

1. A rule has a unique `name`, a `start` spec (a domain plus an optional class list) and a `goal` spec (a domain plus an optional class list). An omitted or empty class list means all classes the domain currently knows.
2. Applying a rule renders a template against the start object. Each non-blank output line MUST be a valid query string in one of the goal domains. Whitespace-only output means the rule does not apply.
3. An invalid generated query, a template error, or a panic during application makes that rule produce no queries for that object. It MUST NOT abort the search or affect other rules. Template rules recover from panics.
4. Rule names are unique across all sources, configuration and compiled. A duplicate name is a fatal engine-build error.
5. A rule (configuration or compiled) whose start or goal domain is not registered is a fatal error. For configuration rules it fails the engine build; for compiled rules it panics at load, since the set of domains is fixed at build time and the error can never recover.
6. A named class that does not exist in the domain is **not** an error, because different clusters have different custom resources. The class is dropped from the rule. If the start or goal set ends up empty, the rule is dropped. Missing classes are collected and logged as a single report.

### Rule sources

7. **Compiled quickrules** are compiled into the binary from `pkg/rules/quickrules/*.qtpl`. Every engine created by the CLI or server includes them. Their metadata (name, start, goal) uses the same schema as configuration rules. At load time:
   - each rule name MUST equal its template function name;
   - names MUST be unique;
   - `start.domain` and `goal.domain` are required.

   Violations of these load checks are fatal. Unknown classes are handled as in rule 6 (dropped and reported); unknown domains are fatal as in rule 5.
8. **Configuration rules** come from the YAML `rules:` section (`what/configuration.md`). They use Go `text/template` with `missingkey=error`. Slim-Sprig functions, the engine functions (`require`, `requireAll`, `query`, `currentRule`, `k8sRouteHost`), domain-contributed functions, and named configuration `templates` are all available. They load without a rebuild.
9. All built-in correlation rules are quickrules. `etc/korrel8r/rules/all.yaml` is intentionally empty, and kept as an include point for user rules. `etc/korrel8r/rules/_samples/` holds historical YAML equivalents for reference only. They are not loaded.
9a. Quickrules that read log, metric or alert attributes accept both the ViaQ/Prometheus names (`kubernetes_namespace_name`, `namespace`, `pod`, ...) and the OTEL names (`k8s_namespace_name`, `k8s_pod_name`, `k8s_deployment_name`, ...), and prefer the OTEL name when both are present. Rules that generate metric or alert queries from a k8s object emit a query with classic labels and a query with OTEL labels: `AllToMetric`, and `PodToAlertOtel`, `DeploymentToAlertOtel`, `DaemonSetToAlertOtel` and `StatefulSetToAlertOtel` alongside the classic `*ToAlert` rules. Rules that generate log queries emit one container selector query, which the log store translates (`what/domains.md` rule 14). PodDisruptionBudget and kubevirt alert rules use classic labels only. [DONE: #584]
10. Configuration rule `start.classes`/`goal.classes` may name **aliases** (`what/configuration.md` rule 6), which are expanded before rules are built.

### Status rules

11. A status rule has a `name`, a `start` spec and a `status` template. When a query result is added to a node, each new object is rendered through the status rules for its class. Each non-blank output line is a status label. The labels are counted per query and reported as `statuses: [{status, count}]` on the node's query counts.
12. Status rule errors are ignored. The object simply contributes no statuses.
13. Built-in status rules are compiled (`quickrules.StatusRules`). Configuration may add more under `statusRules:`.

### Rule graph lifecycle

14. The engine builds an immutable rule-graph snapshot. When a growing domain adds classes, the next operation that reads rules rebuilds the snapshot. That covers searches, rule listing, and graph data. Rules are re-resolved against the new classes, and the new snapshot is published atomically. Searches already running finish on the old snapshot.
15. If a rebuild fails, the error is logged and the previous rules stay in use. The rebuild is not retried until more classes are added.

## Configuration Surface

- `rules[]`: `name`, `start{domain, classes[]}`, `goal{domain, classes[]}`, `result.query` (template).
- `statusRules[]`: `name`, `start{domain, classes[]}`, `status` (template).
- `templates[]`: `name`, `template`. Named templates that can be invoked as `{{template "name" .}}` from rule, status-rule and store templates.
- `aliases[]`: `name`, `domain`, `classes[]`.

User reference: `doc/content/docs/writing-rules.md`, `doc/content/docs/reference/configuration-rules.md`, `doc/content/docs/reference/quickrules.md`.

## Constraints

- Prefer quickrules for built-in, type-safe, performance-sensitive relationships. Prefer configuration rules for user-installable or rapidly iterated ones.
- Quickrule tests are table-driven: a start object goes in, and the expected goal queries come out. Non-applicable inputs are included.
- A rule's start classes must all be in one domain. Its goal classes must all be in one domain.
