# MCP Server

Korrel8r's Model Context Protocol interface for AI agents. It is served over streamable HTTP at `/mcp` by `korrel8r web`, and over stdio by `korrel8r mcp`. User reference: `doc/content/docs/reference/mcp/` and `doc/content/docs/ai-agents.md`.

## Behavioral Rules

### Tools

1. The server registers these tools, in this order:

| Tool | Input | REST equivalent |
|---|---|---|
| `list_domains` | none | `GET /domains` |
| `list_domain_classes` | `{domain}` | `GET /domain/{domain}/classes` |
| `help` | `{domain}` | `GET /help/{domain}`, or `GET /help` if domain is empty |
| `create_neighbors_graph` | `{start, depth}` | `POST /graphs/neighbors` |
| `create_goals_graph` | `{start, goals[]}` | `POST /graphs/goals` |
| `get_objects` | `{query, constraint?}` | `GET /objects` |
| `get_console` | none | `GET /console` |
| `show_in_console` | `{view?, search?}` | `PUT /console/events` |

2. Every tool is implemented by calling the REST API. The REST API is called in-process for `korrel8r web` and `korrel8r mcp`, or remotely by an external embedder. Tool semantics, validation and errors are therefore identical to REST.
3. All tools are annotated read-only, except `show_in_console`, which is annotated destructive because it changes the user's console display.
4. Input arguments are validated against a JSON schema derived from the Go input types. Absent arguments are treated as `{}`. Invalid arguments return a tool error result (`isError`), not a protocol error.
5. Tools with a typed result return both `structuredContent` and a JSON text content item. The output is validated against the output schema.
6. REST errors are returned as tool error results that carry the REST error message.
7. Responses larger than the client's limit are rejected with "korrel8r REST response too large". The default limit is 8 MiB.

### Instructions and descriptions

8. The server instructions tell agents three things:
   - relationships are rule-based, not proof of cause;
   - to explore with `create_neighbors_graph`, or target known classes with `create_goals_graph`;
   - to inspect the graph before fetching full objects with `get_objects`.
9. Tool descriptions include concrete query examples. Console tools state that they only work when the user is logged in to the OpenShift console and has enabled AI navigation.

### Transport and identity

10. Streamable HTTP at `/mcp` uses the same session/auth middleware as REST. The caller's bearer token is forwarded on the internal REST calls, so MCP and REST requests from the same user share a session. That shared session is what makes the console bridge work (`what/sessions-and-security.md`).
11. Stdio (`korrel8r mcp`) uses a single shared session with no HTTP authentication. Store access uses the invoking user's kubeconfig credentials.
11a. The streamable HTTP transport does not use MCP protocol sessions: no `Mcp-Session-Id` is issued, and every request is served by an ephemeral server session closed when the request ends. Sessionless clients (protocol revision >= 2026-07-28, SEP-2575) and legacy clients both work, since all tools are stateless per-request. Idle streamable sessions, if any are ever registered, are closed after 5 minutes.

## Configuration Surface

- `korrel8r web --mcp` (default true) enables `/mcp`.
- `korrel8r mcp` takes the global `--config` and `--verbose` flags.

## Constraints

- `pkg/mcp` is a separate Go module that depends only on `pkg/api`, logr, and the MCP SDK. It MUST NOT import engine, domain, or other main-module packages, so that external MCP hosts can embed it without korrel8r's dependency tree (decision 0002).
- Tool names are a public contract used in agent prompts. Rename them only with a deprecation path.
