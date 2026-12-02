# Korrel8r — Specifications

Korrel8r is a rule-based correlation engine for Kubernetes clusters. It links cluster resources and observability signals (alerts, logs, metrics, traces, network flows, incidents) into a graph by applying rules that turn an object of one class into queries for related objects in another class, possibly in a different domain and store. It runs as a CLI, a REST/MCP server, an MCP stdio server, or as a Go library. These specs cover the main `github.com/korrel8r/korrel8r` module and the `pkg/api` and `pkg/mcp` submodules in this repository.

## Structure

| Layer | Path | Purpose |
|---|---|---|
| **what/** | `.ai/spec/what/` | System contracts. What the system must do: behavioral rules, APIs, data formats, configuration surface. |
| **how/** | `.ai/spec/how/` | Codebase map. How the code is organized: file layout, call graphs, patterns, key abstractions. |
| **decisions/** | `.ai/spec/decisions/` | Architectural decision records (`NNNN-slug.md`). |
| **glossary** | `.ai/spec/glossary.md` | Domain terms (domain, class, query, store, rule, line, edge, session, ...). |

## Scope

In scope: the core domain model, the configuration file format, rules (configuration and compiled quickrules), the correlation engine and traversal, the REST API (`korrel8r-openapi.yaml`), the MCP server, sessions/authentication, built-in domains, the `korrel8r` CLI, memory-pressure protection and self-metrics.

Out of scope:
- The user documentation site under `doc/content`, which is published at https://korrel8r.github.io/korrel8r. It has its own spec: `what/docs-site.md`, including the rule that the guide must stay in sync with the other `what/` files.
- The OpenShift console troubleshooting panel (a separate repo that consumes the REST API and `/console` endpoints).
- The cluster test-setup scripts in https://github.com/korrel8r/config.
- Deployment operators. The Cluster Observability Operator deploys korrel8r in production.
- Contributor workflow, build commands, coding conventions and logging levels. These live in `DEVELOPER.md`.

## Audience

AI agents. Content is optimized for precision and machine consumption. Humans should start with `ARCHITECTURE.md` at the repository root.

## Quick Start

| Task | Start here |
|---|---|
| Understand the system | `what/system-overview.md`, then `how/project-structure.md` |
| Implement or change a domain | `what/domain-model.md`, `what/domains.md`, `how/domain-implementation.md` |
| Add or change a correlation rule | `what/rules.md`, `how/rules-implementation.md`, `pkg/rules/quickrules/doc.go` |
| Change search behavior, limits, truncation | `what/correlation-search.md`, `how/traversal.md` |
| Change the engine, rule rebuilds, or store connections | `how/engine.md` |
| Change a REST endpoint | `what/rest-api.md`, `how/server-stack.md`, then edit `korrel8r-openapi.yaml` and run `make generate` |
| Change MCP tools | `what/mcp.md`, `how/server-stack.md` |
| Change the docs site or a user-guide page | `what/docs-site.md` |
| Authentication, sessions, console bridge | `what/sessions-and-security.md`, `how/server-stack.md` |
| Configuration file or tuning | `what/configuration.md` |
| CLI commands and flags | `what/cli.md` |

## Cross-Reference

| what/ | how/ |
|---|---|
| `what/system-overview.md` | `how/project-structure.md` |
| `what/domain-model.md` | `how/domain-implementation.md`, `how/engine.md` |
| `what/domains.md` | `how/domain-implementation.md` |
| `what/rules.md` | `how/rules-implementation.md`, `how/engine.md` |
| `what/configuration.md` | `how/engine.md` |
| `what/correlation-search.md` | `how/traversal.md` |
| `what/rest-api.md` | `how/server-stack.md` |
| `what/mcp.md` | `how/server-stack.md` |
| `what/sessions-and-security.md` | `how/server-stack.md` |
| `what/cli.md` | `how/project-structure.md` |

## Conventions

- **Rule numbering:** behavioral rules are numbered sequentially within each what/ file. Numbers are stable identifiers. Do not renumber: leave a gap when a rule is removed, and use sub-numbers such as 16a or 16b when a rule is inserted. This keeps external references (issues, PR descriptions) valid.
- **Planned changes lifecycle:** mark unimplemented behavior `[PLANNED]` or `[PLANNED: #NNN]` (GitHub issue in `korrel8r/korrel8r`) or `[PLANNED: KI-N]` (an item in `doc/dev/known-issues.md` that has no issue yet) inline next to the rule it affects. When it is implemented, update the rule text to describe the actual behavior and change the marker to `[DONE: #NNN]`. `[DONE]` markers are cleanup candidates: remove them in a later pass once the rule text fully reflects the shipped behavior. In Planned Changes tables, strike through completed entries (`~~#NNN~~`) instead of deleting them, so readers can see what changed recently.
- **Constraints:** component-specific constraints go in the Constraints section of the relevant what/ file, next to the behavioral rules. Development conventions (build, test, lint, generation, logging levels) go in `DEVELOPER.md`.
- **Authority:** what/ specs are authoritative for behavior. how/ specs are authoritative for implementation. When they conflict, what/ wins. `korrel8r-openapi.yaml` is the authoritative REST schema. `what/rest-api.md` summarizes it and adds behavior the schema cannot express.
- **Generated sources:** never document generated files (`gen-openapi.go`, `*.qtpl.go`, `applyfuncs.go`, `pkg/domains/*/doc.md`) as places to edit. Point to their sources.
- **When to create a new file vs. extend an existing one:** a concern with its own lifecycle and configuration surface, which can be understood on its own, gets its own file. A capability added to an existing component goes in that component's file.
