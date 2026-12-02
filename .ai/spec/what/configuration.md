# Configuration

The korrel8r configuration file format: what is accepted, how files combine, and the defaults. Full user reference: `doc/content/docs/reference/configuration.md`.

## Behavioral Rules

### Loading

1. Configuration is YAML or JSON, parsed **strictly**: unknown fields are errors.
2. The source may be a file path or an absolute URL. URLs are fetched with HTTP GET, and a non-200 status is an error.
3. `include:` lists further files or URLs. A relative include is resolved against the including file's location: URL resolution when the base is a URL, and directory-relative otherwise. Each source is loaded at most once, so cycles are harmless.
4. `tuning:` is allowed **only in the top-level file**. A `tuning` section in an included file is an error.
5. Every configuration rule MUST have a `name`. A rule without one is an error.

### Aliases

6. `aliases[]` define `{name, domain, classes[]}`. Aliases are global across all loaded files. An alias with no domain, an alias with no classes, and a duplicate alias name are all errors. Aliases may reference other aliases and are expanded transitively. Expansion applies to rule start and goal class lists in the same domain.

### Stores

7. `stores[]` is a list of string maps. `domain` is required and names a registered domain. Any other keys are domain-specific (`what/domains.md`).
8. Store entries with identical configuration maps for the same domain are de-duplicated.
9. Every store value is a Go template, which is re-expanded each time the store is created or recreated. That lets values such as `{{k8sRouteHost "openshift-monitoring" "thanos-querier"}}` track the cluster.
10. Listing stores (REST `GET /domains`, CLI `stores`) shows the **expanded** values. While a store is in error, the listing also shows `error` (the most recent error message) and `errorCount` (cumulative failures). The `error` field is cleared once the store is successfully (re-)created; `errorCount` is never reset. [DONE: KI-2]

### Templates

11. `templates[]` define named templates that are available in all rule, status-rule and store templates. An invalid named template is a fatal engine-build error.

### Tuning

12. `tuning` fields and defaults:

| Field | Default | Meaning |
|---|---|---|
| `totalLimit` | 0 (unlimited) | Server cap on unique objects retained per traversal. |
| `totalQueryLimit` | 0 (unlimited) | Server cap on unique queries accepted per traversal. |
| `memoryLimit` | 0 (auto) | Absolute byte threshold for memory pressure, e.g. `768Mi`. Negative disables the guard. |
| `memoryPressureLimit` | 80 | Percent of the available memory limit at which searches are canceled. |
| `memoryPressureReset` | limit − 10, min 1 | Percent below which pressure clears. MUST be lower than the limit. |
| `requestTimeout` | 0 (none) | Timeout for incoming requests and outgoing store requests. SSE is exempt. |
| `sessionTimeout` | 0 (none) | Idle timeout for per-user sessions. |
| `storeRetryInterval` | 10s | Minimum interval between store re-creation attempts after an error. |
| `unsafeSharedSession` | false | Disable authentication and share one session among all requests (development only). |

13. Durations use Go duration syntax (`30s`, `1m`). Byte sizes accept Kubernetes quantity syntax (`768Mi`).

## Configuration Surface

Top-level keys: `stores`, `rules`, `statusRules`, `aliases`, `templates`, `include`, `tuning`. See also `what/rules.md` for the rule and status-rule schemas.

Built-in files:
- `etc/korrel8r/openshift-svc.yaml`: in-cluster deployment, with `requestTimeout: 1m` and `sessionTimeout: 5m`.
- `etc/korrel8r/openshift-route.yaml`: out-of-cluster use, with route-discovered hosts and `log.direct: true`.
- `etc/korrel8r/rules/all.yaml`: include point for user YAML rules. It is empty by default.

## Constraints

- The `config` package types double as Kubernetes resource spec types (`+kubebuilder:object:generate=true`). Field names and JSON tags are an API surface for operators that embed them. Change them compatibly.
