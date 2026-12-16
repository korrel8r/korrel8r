# Documentation Site

The user guide and reference at `doc/content/`, published at https://korrel8r.github.io/korrel8r. The specs are the source of truth for behavior; the docs site is the human-facing rendering of it and must not contradict them.

## Behavioral Rules

### Structure

1. The site lives in `doc/content/docs/` with a landing page at `doc/content/_index.md`.
2. Content is split into:
   - Hand-written user guide pages (`introduction.md`, `getting-started.md`, `command.md`, `configuring-stores.md`, `writing-rules.md`, `statuses.md`, `security.md`, `client.md`, `troubleshooting-panel.md`, `other-uses.md`, `ai-agents.md`).
   - Generated reference pages under `reference/`: `cmd/` (from `korrel8r doc markdown`), `configuration.md` and `configuration-rules.md` (from the configuration structs), `domains/` (from each domain's `doc.md`), `mcp/`, `metrics/`, `quickrules.md`, `rest/`, `template-functions.md`, `user-access.md`.
3. Generated pages must never be hand-edited: edit the source and regenerate (`make generate`, or the generator named in `.ai/spec/how/project-structure.md`).

### Sync with the specs

4. When a change to the software alters behavior described in a `what/` spec, the corresponding user-guide page is updated in the same change. The mapping of guide pages to spec files:

| Guide page | Source of truth |
|---|---|
| `command.md` + `reference/cmd/` | `what/cli.md` |
| `configuring-stores.md`, `reference/configuration.md`, `reference/configuration-rules.md` | `what/configuration.md`, `what/domains.md` |
| `writing-rules.md`, `reference/quickrules.md` | `what/rules.md` |
| `statuses.md`, `introduction.md` (correlation concepts) | `what/correlation-search.md`, `what/domain-model.md`, `what/system-overview.md` |
| `security.md`, `reference/user-access.md`, `troubleshooting-panel.md` | `what/sessions-and-security.md` |
| `client.md`, `reference/rest/`, `reference/mcp/` | `what/rest-api.md`, `what/mcp.md` |
| `reference/metrics/` | `what/system-overview.md` (self-metrics) |

5. Rule numbers, ticket markers (`[PLANNED]`/`[DONE]`), known-issue IDs and internal spec paths do not appear in user-facing docs. Docs describe shipped behavior only; unreleased planned behavior is not documented.
6. Known defects that affect users are documented on the relevant guide page as limitations.
7. When docs and specs disagree, the code and specs are checked first: either the docs are stale (fix the docs) or the code has a bug (fix per `.ai/spec/README.md`). Docs are never silently changed to match unverified behavior.

## Configuration Surface

- Site build and deployment configuration lives outside the specs (Hugo setup, CI); only the content is specified here.

## Constraints

- Never run `go mod tidy` in `doc/`. `doc/go.mod`'s `require github.com/imfing/hextra` is the Hugo theme, mounted via `hugo.yaml` and not imported by any Go package, so `go mod tidy` removes it and breaks the site build. Keep the line (marked `// indirect`) when updating doc module dependencies.
- Docs must not contradict any `what/` rule. Behavioral detail belongs in the specs; the guide explains and demonstrates it.
- The docs site is a separate audience from the specs: humans reading `doc/content/`, not agents reading `.ai/spec/`. Do not copy spec tables wholesale; link to the published site where a guide page already covers the topic.
