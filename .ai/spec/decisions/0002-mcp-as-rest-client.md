# 0002. MCP server as a pure REST client, with separate api/mcp modules

- **Status:** Accepted
- **Date:** 2026-07-17
- **References:** commit 6956b8d2 "refactor: MCP server as pure REST HTTP client"

## Context
The MCP server called engine functions directly. That duplicated the REST layer's validation, conversion and error handling, and tied any MCP embedder to korrel8r's full dependency tree (Kubernetes clients, all domains).

## Decision
- The MCP server (`pkg/mcp`) is a pure HTTP client of the REST API.
- In-process use goes through `NewClientForHandler`, which calls the REST `http.Handler` directly and forwards the bearer token from the request context.
- `pkg/api` (API types, spec, token helpers) and `pkg/mcp` are separate Go modules. `pkg/mcp` depends only on `pkg/api`, logr and the MCP SDK.
- REST endpoints were added for operations MCP needed: `/help`, `/help/{domain}`, `GET /console` and `PUT /console/events`.
- TokenReview (with its k8s dependencies) was split into `pkg/tokenreview`.

## Consequences
- MCP and REST behavior can't diverge: there is one implementation of each operation.
- External hosts can embed the korrel8r MCP tools against a remote korrel8r.
- Every new MCP capability needs a REST endpoint first.
- Each MCP-over-HTTP call passes through the session middleware twice (on `/mcp`, then on the internal REST mux).
- `pkg/api` and `pkg/mcp` are versioned and released separately, and the main module requires released versions (see 0005).
