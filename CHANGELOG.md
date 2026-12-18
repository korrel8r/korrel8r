# Change Log

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](http://keepachangelog.com/)
and this project adheres to [Semantic Versioning](http://semver.org/).

## [Unreleased]

## [0.13.9] - 2026-12-16

### Changed
- Replace Gin with Go's standard `net/http` for REST and MCP HTTP routing, reducing dependencies.
  This changes some HTTP behaviour:
  - A request with an unsupported method returns 405 with an `Allow` header, instead of 404.
  - A URL with a trailing slash, for example `/api/v1alpha1/domains/`, returns 404 instead of redirecting.
  - `domain not found` errors are no longer duplicated in the error message.

### Added
- Discover new Kubernetes custom resource classes when CRDs change and rebuild correlation and status rules for them without restarting.
- OTEL attribute support for log, metric and alert correlation: log container selectors are translated to LogQL at execution time in the label dialect detected from the Loki labels API (cached per tenant); OTEL wins if both dialects are present, ViaQ is the fallback, and `k8s_pod_label_*` becomes `k8s_pod_labels_*` to match the Kubernetes attribute processor.

### Fixed
- Catch CRD changes missed while a watch was down, update preferred API versions on discovery, and retry a failed CRD watch with back-off; a new store replaces the CRD watch only if it is failing.
- Enforce `queryLimit` strictly during traversal and avoid truncation caused by a low `queryLimit`.
- An invalid start query now returns an error response with the back-end error message instead of an empty graph.
- Compare absolute `tuning.memoryLimit` against cgroup or Go runtime usage even without a finite cgroup limit or `GOMEMLIMIT`.
- An unknown rule domain is now fatal for quickrules too.
- Remove the unused `errors` graph option.
- MCP: support sessionless clients (suppress `Mcp-Session-Id`, serve each streamable HTTP request with an ephemeral session) and stop leaking a server session per request.

### Performance
- Speed up netflow object ID hashing, the hottest CPU path in graph traversal (BenchmarkNeighbors depth 3: 2.7ms to 0.9ms/op), fixing a hash-collision bug between concatenated attribute values.

## [0.13.8] - 2026-11-20

### Changed
- Lower the minimum Go version for the main and MCP modules to 1.26.0 while retaining Go 1.26.11 as the preferred build toolchain for standard library security fixes.

## [0.13.7] - 2026-11-18

### Performance
- Cache neighborhood routing for repeated searches with the same engine, start class, and depth; reduce traversal allocations and duplicate-check work.

### Changed
- Use a Go workspace for local development across the main, API, and MCP modules instead of local `go.mod` replacements. Tools are built from the separate `tools` module into `_bin/`. Workspace modules share dependency versions, including `pflag` v1.1.0, which changes generated CLI help text.
- Update the preferred Go build toolchain to 1.26.11 without raising the minimum Go version, and validate pinned tools during linting.
- Automate fetching and updating the cluster test setup scripts with `make test-setup`.
- Update Go dependencies, including controller-runtime.

## [0.13.5] - 2026-11-16

### Changed
- Go modules require Go 1.26.10 again (0.13.4 required 1.26.11) so downstream users are not forced to upgrade.
  CI builds release binaries with Go 1.26.11 to include the `net/http` fix for GO-2026-6859.

## [0.13.4] - 2026-11-12

## [0.13.3] - 2026-11-06

### Fixed
- MCP schemas and argument validation now accept any JSON value for serialized start objects and graph results, rather than treating `json.RawMessage` as an array of bytes.

## [0.13.2] - 2026-11-05

## [0.13.1] - 2026-11-05

### Added
- MCP `instructions` tool returns the server instructions for clients that do not use
  the instructions provided during MCP initialization.

## [0.13.0] - 2026-11-04

### Added
- Metric queries support `?namespace=NS` suffixes for namespace-scoped
  Prometheus access; multiple namespaces are supported.
- `mcp.Registrations` exposes tool definitions and handlers for embedding in
  other MCP servers. `mcp.Client.MaxResponseBytes` bounds REST responses.
- MCP annotations identify `show_in_console` as state-changing and the other
  tools as read-only.

### Changed
- **Breaking:** Removed `mcp.AddTools` and `mcp.Server.AllTools` in favor of
  `mcp.Registrations`. `pkg/api` and `pkg/mcp` are now separate Go modules.
- Release automation tags the root, API, and MCP modules with the same version.
- Updated Go dependencies and CI to use Go 1.26.

### Fixed
- Metric store errors now report when namespace parameters were ignored.

## [0.12.3] - 2026-10-01

### Added
- Traversal budgets to limit the total number of objects and queries.
- Cancel searches under memory pressure.
- Add `govulncheck` to `make all` and CI.

### Performance
- Improve traversal performance and memory use with a compact immutable topology
  indexed by integer IDs.

### Changed
- Kubernetes objects no longer include the unused `metadata.managedFields` field,
  reducing memory use in correlation results and omitting it from CLI output and
  REST responses with `?results=true`.
- `korrel8r.Class` implementations must be comparable; the rule graph now indexes
  classes by value rather than by `String()`. Domains whose `Class` is a
  non-comparable type, or which return equal `String()` values for unequal
  classes, must be updated.
- Remove the Prometheus Alertmanager dependency; update dependencies and docs.

## [0.12.2] - 2026-09-16

### Added
- `korrel8r domains` command to match `/domains` REST endpoint.

### Fixed
- Outward-only neighbor search algorithm.
- Enable metric collection in cluster.
- Client-side limits for alert domain.
- Direct tempo lookup via `/api/traces/<trace-id>` (#185).
- Span deduplication and double-counting in Tempo responses.

### Changed
- Removed unused go submodules, updated all dependencies and tools.
- Documentation updates: hextra theme, AI section, store configuration, security.

## [0.12.1] - 2026-08-26

### Added
- Rules relating operators.
- `currentRule` template function for access to rule metadata in templates.
- `--metric-file` flag to dump metrics to file after run.
- Compile rules with quicktemplate for faster, type-safe rule evaluation.

### Fixed
- Treat "invalid-query" as "not-found", not an error.
- Don't revisit start node in neighbor graphs (#431).

### Performance
- Allow concurrent store calls, improve search performance.
- Delayed store retry, avoid reconnect storms on broken store.

### Changed
- Moved all existing rules to quickrules.
- Changed cluster test marker from `Cluster` to `_cluster`.

## [0.12.0] - 2026-08-06

### Added
- Reusable named templates in rule configuration.
- Metric correlation rules.
- Improved rule coverage for k8s domain.
- `assert` and `required` template functions for rule guards.

### Fixed
- Metric Object type for template compatibility.
- Removed problematic NodeToPods rule.
- Correct config image replacement.

### Performance
- Concurrent search algorithm.
- Reduced copying of graph structs.
- Cache/pre-compute metric labels on hot path.

### Changed
- Moved tools to separate Go submodule.
- Replaced `make test-no-cluster` with `make test NO_CLUSTER=1`.

## [0.11.6] - 2026-07-23

### Fixed
- Set input schemas in mcp.AddTools for proper tool discovery.

## [0.11.5] - 2026-07-23

### Changed
- Exported `mcp.AddTools` and `mcp.Instructions` for external MCP clients.

### Performance
- Pre-calculate metric and FindLine in graph traversal.

### Dependencies
- Bump google.golang.org/grpc from 1.82.0 to 1.82.1.

## [0.11.4] - 2026-07-22

### Added
- KubeVirt correlation rules for VM troubleshooting.
- New REST endpoints: GET /help, GET /help/{domain}, GET /console, PUT /console/events.
- `pkg/api` and `pkg/mcp` as independent Go submodules for external MCP clients.

### Changed
- MCP server refactored as a pure REST HTTP client.

### Fixed
- Missing panic recovery in MCP stdio router.

## [0.11.3] - 2026-07-14

### Security
- CVE-2026-42151: Upgraded prometheus client and other dependencies (COO-1892).

### Added
- Query limit parameter on constraints to control traversal breadth.

### Fixed
- Kubernetes domain now rejects non-existent classes.
- Single console per session to prevent stale updates.

### Changed
- Simplified console connection logic.
- Separated request/response logs for MCP and HTTP.

## [0.11.2] - 2026-06-26

### Added
- Kube-health status check for korrel8r (#367).
- Prometheus metrics for monitoring (#123).
- Documentation for admin and non-admin user access patterns.

### Changed
- **BREAKING**: Replaced `--profile`/`--profilePath` with standard Go profiling flags (`--cpuprofile`, `--memprofile`, etc.).
- Replaced `encoding/json` with faster `bytedance/sonic` JSON package.
- Concurrent-safe domains with query interning.
- Reduced default constraint limit, added limit to result size.
- Restructured and updated user documentation.

### Performance
- Reduced memory allocations in graph construction and traversal.
- String caching and interning for reduced allocations.
- Simplified graph traversal code.

### Fixed
- Broken links in command reference documentation.
- Minor test failures and test issues.
- Lint warnings in MCP and REST code.

## [0.11.0] - 2026-05-26

### Added
- Use TokenReview to get per-user sessions.
- MCP `get_objects` tool, equivalent to REST `/objects` endpoint.
- Constraint argument to REST `/objects` endpoint.
- Alert-status rule and status rules on korrel8r graph result nodes.
- Support for non-admin users to correlate Loki alerts (COO-1307).
- CLI `describe` command and domain doc generation.

### Fixed
- MCP/REST communication and MCP documentation.
- Better control of request logging.
- Neighbor traversal to follow multiple paths to the same class.
- Missing to-alert rules.
- Stale console update requests stuck in korrel8r.
- Robust console connection, authentication, and error handling.
- Display logging alert correctly (COO-1307).
- Out-of-cluster server tests need `--unsafe-shared-session`.

### Changed
- Converted all documentation to markdown.
- Updated dependencies and workflow configuration.

## [0.10.0] - 2026-04-21

### Added
- Experimental MCP API for agent/console interaction.
- Improved REST and MCP description, MCP doc tool.
- New rules to/from k8s:Node.
- Sessions to separate multi-user state (#325).
- Allow IANA, Go, or OpenSSL names for cipher suites and curves.
- Stamp korrel8r version in OpenAPI spec.

### Changed
- Adjusted log levels, added logging guide.
- Remove paths to empty goals from results.

### Fixed
- Lock-free session pool, other cleanup.
- No go type dependencies in openapi spec.
- Fix go package dependencies causing oapi-codegen to fail.
- Display the logging alert in Korrel8r.

## [0.9.1] - 2026-03-02
- feat: Add TLS profile (min version, ciphers, curves) to HTTPS server

## [0.9.0] - 2026-02-25

### Fixed
- fix: fix log record order, use stable sort by timestamp
- fix: Consistent spelling "neighbor". "neighbour" kept for compatibility, but deprecated.

### Added

- Daily developer images available at `quay.io/korrel8r/korrel8r:dev-latest`
- Add REST API to get the list of classes for each domain #278
- Experimental: Add custom slash claude command to generate rules
- Optionally include JSON object data in result graphs: `results` flag on command line or REST.

### Changed
- doc: Updated user guide
- fix: Improve store connect error handling

## [0.8.4] - 2025-10-29

### Fixed
- Invalid Loki labels in log queries
- Neighborhood searches exceeding requested depth.

### Changed
- performance: De-duplicate netflows with same network parameters.

## [0.8.3] - 2025-10-21

### Added
- Allow rule templates to generate multiple queries.
- Add rules connecting operator to k8s resources
- Add rule for Event.event.k8s.io type events.

### Changed
- performance: More efficient and effective goal search.
- performance: Avoid repeated application of failed rules.

### Fixed
- fix: Missing nil pointer check in traverser.run
- fix: Regression in log rules
- fix: COO-1250 Korrel8r can not access custom alerts
- fix: Correct tempo store URL, remove incorrect user-workload URLs.
- fix: Log limits and ordering.
- fix: Neighborhood searches find all nodes.
- fix: Allow rules to handle cluster-scoped objects correctly

## [0.8.2] - 2025-09-10

### Added
- Support for logs stored in the OTEL format.
- Log output from k8s/client-go package included in logs.
- Rules to correlation virtual machine resources

### Changed
- BREAKING CHANGE: combined otellog and podlog domains into log domain.
  - Both OTEL AND Viaq log objects are now flat maps with "_" separated keys.
  - New k8s query syntax for all logs: {name: namespace: labels: fields: containers:}
  - Still supports LogQL queries for stored logs.
  - Default config: store first, fall back to direct API server access.

### Changed
- Replaced Swagger 2 specification with OpenAPI 3, updated REST API code.
- Added authorization present/absent in debugging logs (no auth material included)
- Added doc/lab/model-context-protocol.adoc with MCP experiments.

### Removed
- Dropped Built-in swagger UI, use curl or korrrelrcli as client instead.

### Fixed
- Fixed bug causing panic if invalid class was passed to the REST API in a goal search.

## [0.8.1] - 2025-05-23


## [0.8.0] - 2025-02-12

### Changed
- BREAKING CHANGE: k8s field names are now "lowerCase" serialized JSON style, not "UpperCase" Go style.
  Affects k8s rule templates, which are now compatible with `kubectl -o template`.

### Fixed
- Wildcard rules (empty start and goal) were not being processed.

### Added
- k8s can handle any resource type defined in the connected API server, not just a compiled-in set.
  Uses the runtime API server and unstructured map objects and the runtime API server.
- incidents domain: Incidents group alerts into higher-level groups. 
- Added DependentToOwner rule to follow k8s ownerReferences
- Improved diagnostic logging: de-duplicate errors, better log messages.
- Added --rules flag to korrel8r goals, neighbors
- File-based mock stores for internal testing.

## [0.7.6] - 2024-12-19

### Fixed
- Clean up command line, logging levels.
- Apply constraint timeout to total operation length.

### Added
- feat(#182): Faster concurrent graph traversal
- Profiling options
- Commands: goals, neighbors

## [0.7.5] - 2024-11-22

### Fixed
- fix(COO-557): Remove spurious '|json' in log queries.
- fix(COO-563): Korrel8r does not interrupt over-long queries.
- fix(COO-558): Fix parsing of complex promql queries.

## [0.7.4] - 2024-11-12

### Added
- Adjust log verbose level via API at runtime.
- Added "ndjson" output type

### Fixed
- Trace domain fixes: OTEL rules, tempo select clauses and constraints, handle missing attributes. 

## [0.7.3] - 2024-11-01

### Fixed
- General overhaul of project documentation.
- Always include start node in neighbors search
- Fix nil pointer errors in REST error handling.
- Re-organized trace domain for better OTEL compliance.
- Trim trailing/leading whitespace from query strings.

## [0.7.2] - 2024-08-23

### Fixed
- #156: Enable errors for missing values in templates

## [0.7.1] - 2024-08-22

### Removed

- Removed deprecated `korrel8r web` command line flags `--http` and `--rest`
- Removed `korrel8r --profile=<type>` flag, use `korrel8r web --profile`

### Added
-  `korrel8r web --profile` to enable/disable http profiles.

## [0.7.0] - 2024-08-22

### Fixed

- [Delegate HTTP header credentials from REST API to stores](https://github.com/korrel8r/korrel8r/issues/120)
  Korrel8r now impersonates the Authorization header to act on behalf-of its callers.
- [Authentication and Authorization for restricted access](https://github.com/korrel8r/korrel8r/issues/73)
- [Use strict parsing to catch query errors.](https://github.com/korrel8r/korrel8r/issues/107)
- REST API fix invalid JSON in responses, return [] instead of null for empty lists.
- Bugs in forwarding REST authorization tokens to stores.
- Various other bug fixes.

### Added
- Trace domain to support traces in a Grafana Tempo store.
- Mock store for unit tests, moved cluster tests to test/openshift.
- Default constraints and timeouts to avoid slow response times caused by excessively large responses.
  - Defaults can be over-ridden by REST and command-line options.
  - DefaultDuration queries for only an hour of of data.
  - DefaultLimit restricts queries to at most 1000 result objects.
  - DefaultTimeout limits query latency to 5 seconds.

## [0.6.6] - 2024-06-04

### Added
- "objects" operation on REST APIs

### Fixed
- Error messages for REST API.
- Swagger page to use host from URL for "try it out"
- Switch to ubi8 base image, Makefile cleanup.

## [0.6.4] - 2024-05-29

### Removed

- Korrel8r web API server has been removed from the `korrel8r` command.
  Replaced by http://github.com/korrel8r/client, a REST client and visualization tool.

### Deprecated

- `korrel8r web` command line flags:
  - `korrel8r web --html` - use the new `korrel8rcli` command instead.
  - `korrel8r web --rest` - no longer required, REST server is always activated.

### Added

-  [New rules: ConsolePlugin, PodDisruptionBudget](https://github.com/korrel8r/korrel8r/commit/98f449b8a764e213dfb0c5c8ae37763bb6b88907)
- `korrel8r web --spec` dumps the OpenAPI specification for korrel8r to stdout or a file.

### Fixed

- [Fix in-cluster service accounts and certs.](https://github.com/korrel8r/korrel8r/issues/116)
- [OSC-8 Korrel8r does not deply on Openshift 4.15 due to security profile restrictions bug](https://github.com/korrel8r/korrel8r/issues/105)
- [Add Changelog for Korrel8r releases](https://github.com/korrel8r/korrel8r/issues/102)


## [0.6.3] - 2024-05-14

No change log was kept up to this release, use `git log` for git commit history.
