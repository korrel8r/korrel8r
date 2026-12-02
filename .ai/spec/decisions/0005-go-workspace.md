# 0005. Go workspace instead of replace directives

- **Status:** Accepted
- **Date:** 2026-11-18
- **References:** commit 74c83610 "chore: remove replace directives, use go workspace"; RELEASE.md

## Context
After `pkg/api` and `pkg/mcp` became separate modules (0002), local development used `replace` directives. Those break `go install …@version` for downstream users and can leak unreleased code into release builds.

## Decision
`go.work` includes the main module, `pkg/api`, `pkg/mcp` and `tools`. Module `go.mod` files require **released** versions of the submodules. Pinned tools are declared in `tools/go.mod` and run with `go tool`. `doc/` stays a separate module outside the workspace.

## Consequences
- Local builds use the checkout. Consumers resolve released versions.
- `GOWORK=off` checks standalone module resolution, and releases must publish the submodules first (see RELEASE.md).
- Workspace modules share one dependency graph, so a tool update can raise transitive versions elsewhere. `make check-tools` guards against this.
