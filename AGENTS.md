# Agent Instructions

Korrel8r is a rule-based correlation engine for Kubernetes observability signals.
It runs as a CLI, a REST/MCP server, or a Go library.

## Specs: read first

`.ai/spec/` is the authoritative description of the system. Before you change code or answer questions about behavior, read `.ai/spec/README.md`. Then load only the files that its Quick Start table lists for your task.

- `what/` defines behavior: numbered rules, APIs, configuration and constraints. When code and `what/` disagree, the code has a bug or the spec is stale. Find out which before you change either one.
- `how/` maps the code: modules, data flow and gotchas. Use it in place of broad exploration.
- `decisions/` records why the architecture is the way it is. Don't undo a decision without writing a superseding record.
- `glossary.md` defines domain terms.

## Keep specs in sync

A change is incomplete until the specs match it.

- **Behavior change:** update the affected `what/` rules in the same change. Rule numbers are stable identifiers. Never renumber: leave gaps, and use sub-numbers such as `16a`.
- **New or unimplemented behavior:** mark it `[PLANNED: #NNN]`, using the GitHub issue in `korrel8r/korrel8r`. When it ships, rewrite the rule to describe the actual behavior and change the marker to `[DONE: #NNN]`.
- **Structural change:** update the `how/` file when you move files, rename key symbols or change data flow.
- **Architectural choice that is costly to reverse:** add `decisions/NNNN-slug.md`.
- **Known defects:** `doc/dev/known-issues.md` lists them (`KI-N`). The specs reference them with `[PLANNED: KI-N]`. Fixing one means updating both.
- **Human docs:** if the architecture changes, update `ARCHITECTURE.md` too.

## Working rules

- Keep changes focused, and preserve unrelated working-tree changes.
- Inspect the implementation and nearby tests before editing. Follow the conventions of the package you're in.
- **Generated files:** never hand-edit them. Edit the source and run `make generate`. Sources:
  - `korrel8r-openapi.yaml` for the API code (`gen-openapi.go`);
  - `*.qtpl` for the compiled quickrules (`*.qtpl.go`, `applyfuncs.go`);
  - each domain's `doc.go` for its generated `doc.md`.
- **Rules:**
  - compiled quickrules: `pkg/rules/quickrules/doc.go`;
  - configuration rules: `etc/korrel8r/rules/` and the user guide.
- **Security:** never log or return bearer tokens. Never query stores with korrel8r's own credentials on behalf of a caller. See `.ai/spec/what/sessions-and-security.md`.

## Validation

Run the narrowest relevant tests first, for example `go test ./pkg/<changed>/...`. Then widen the scope as appropriate:

- `make test NO_CLUSTER=1`;
- `make lint`, which **modifies files**;
- `make test`, which needs a cluster.

Tests named `*_cluster*` need a live cluster.

Before finishing:
- check `git diff` and `git status`;
- report the commands you ran;
- report any cluster-dependent checks you skipped.

## Other references

- [DEVELOPER.md](DEVELOPER.md): contributor workflow, coding conventions, logging levels, tool updates and cluster setup.
- [CONTRIBUTING.md](CONTRIBUTING.md): contribution requirements.
- [doc/dev/README.md](doc/dev/README.md): measurement procedures and known issues.
- `make help`: build targets and variables.
- User guide sources: `doc/content/`, published at https://korrel8r.github.io/korrel8r.
