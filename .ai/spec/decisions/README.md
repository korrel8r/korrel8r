# Architectural Decisions

Records of significant architectural decisions: what was decided, why, and what it costs. They explain *why* the code and specs look the way they do. Behavior itself is specified in `what/`.

## Format

One file per decision, named `NNNN-slug.md`, numbered sequentially from `0001`. Numbers are never reused. To reverse a decision, add a new record that supersedes the old one, and mark the old one `Superseded by NNNN`.

```markdown
# NNNN. Title

- **Status:** Proposed | Accepted | Superseded by NNNN
- **Date:** YYYY-MM-DD
- **References:** commits, issues, PRs

## Context
The forces at play and the problem being solved.

## Decision
What was decided.

## Consequences
What becomes easier or harder, and the constraints this places on future work.
```

## When to write one

Write a record for a choice that constrains future work and would be expensive to reverse. Examples: module boundaries, protocol layering, security model, data-format contracts, and replacing a major dependency. Routine refactors don't need one.

## Index

| # | Title | Status |
|---|---|---|
| 0001 | Compiled quickrules for built-in rules | Accepted |
| 0002 | MCP server as a pure REST client, with separate api/mcp modules | Accepted |
| 0003 | Per-user sessions with delegated authorization | Accepted |
| 0004 | Traversal limits return partial graphs, not errors | Accepted |
| 0005 | Go workspace instead of replace directives | Accepted |
| 0006 | Remove bytedance/sonic, use standard JSON | Accepted |
| 0007 | Use go-task/slim-sprig instead of Masterminds/sprig | Accepted |
