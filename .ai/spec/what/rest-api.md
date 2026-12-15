# REST API

The HTTP/JSON API served by `korrel8r web` under base path `/api/v1alpha1`. The schema source of truth is `korrel8r-openapi.yaml`. This file summarizes the operations and records behavior the schema does not express. User reference: `doc/content/docs/reference/rest/` (generated).

## Behavioral Rules

### Operations

1. Endpoints, relative to `/api/v1alpha1`:

| Method & path | operationId | Behavior |
|---|---|---|
| `GET /domains` | listDomains | Domains with a one-line description and expanded store configs (`what/configuration.md` rule 10). |
| `GET /domain/{domain}/classes` | listDomainClasses | Class names in a domain. 404 if the domain is unknown. |
| `GET /help` | help | Full descriptions of all domains concatenated, as `{documentation}`. |
| `GET /help/{domain}` | helpDomain | One domain's description. 404 if unknown. |
| `GET /objects?query=Q[&constraint...]` | objects | Executes one query and returns a JSON array of objects. Empty is `[]`, never `null`. |
| `POST /graphs/neighbors` | graphNeighbors | Body `{start, depth}`. Returns a graph. |
| `POST /graphs/neighbours` | graphNeighbours | Deprecated alias of `/graphs/neighbors`. |
| `POST /graphs/goals` | graphGoals | Body `{start, goals[]}`. Returns a graph. |
| `POST /lists/goals` | listGoals | Body as for graphGoals. Returns only the goal-class nodes, as an array. Empty is `[]`. |
| `PUT /config?verbose=N` | setConfig | Changes the process-wide log verbosity at runtime. |
| `GET /console` | getConsole | Returns the console state last reported by the browser. 404 if none. |
| `PUT /console` | setConsole | The browser reports its current view/search. The state is validated and normalized, then stored. |
| `PUT /console/events` | showInConsole | An agent asks the connected browser to display a view/search. 404 if no console is listening. |
| `GET /console/events` | consoleEvents | Server-Sent Events stream of display requests for the browser. |

2. `GET /api/v1alpha1` returns the OpenAPI spec as JSON. `GET /` returns a plain-text page that lists the version and all served paths.
3. Graph endpoints accept the query options `options[rules]` and `options[results]` (`what/correlation-search.md` rules 25–26). There is no `options[errors]`; it was accepted but never implemented, and has been removed.

### Status codes and errors

4. Every error response body is JSON `{"error": "message"}`.
5. Status code mapping:
   - malformed body or parameters, or an invalid query, class or start → **400**;
   - an unknown domain, a store failure, or a search failure → **404**. A timed-out search is not a failure: it returns **200** with a partial graph and truncation metadata;
   - no console connected → **404**;
   - a second SSE listener on the same session → **409**;
   - authentication failure → **401**;
   - session creation failure → **500**;
   - a handler panic → **500** with `{"error":"internal error"}`, if no response has started. Panic details are logged and never sent to the client.
6. Request-body JSON syntax errors use the standard Go `encoding/json` messages. These messages are part of the API.
7. A truncated search is **200** with `truncation` in the body. The headers `X-Korrel8r-Truncated: true`, `X-Korrel8r-Truncated-By: <condition>` and `X-Korrel8r-Truncated-Limit: <n>` are also set. Endpoints that do not return a graph, such as `/lists/goals`, expose truncation only through these headers.

### Middleware

8. Every API route (including `/` and the spec route) goes through panic recovery, session/auth middleware, metrics, and request logging. `/metrics` is outside the session/auth middleware.
9. `tuning.requestTimeout` applies as a deadline to the request context. `GET /console/events` detaches from that deadline but still ends when the client disconnects. A search that exceeds the deadline returns a successful partial graph with truncation metadata, not an error.

### Console SSE

10. Only one SSE listener per session is allowed at a time. A second listener gets 409 before the stream starts.
11. The stream sends a `:keepalive` comment every 3 seconds. Each display request is sent as one event.
12. `PUT /console/events` succeeds only if a listener is ready to receive at that moment. Otherwise it returns 404 ("no console is connected"). Updates are not queued.
13. When the listener disconnects, the stored browser state (`GET /console`) is cleared.
14. Console payloads are validated against the session engine:
    - `view` MUST parse as a query, and is normalized to its canonical string;
    - `search` MUST contain exactly one of `goals` or `neighbors`, with a valid start and goal classes.

### Optional endpoints

15. With `--httpprofile`, Go pprof endpoints are served under `/debug/pprof/`, behind the session middleware.

## Configuration Surface

- `korrel8r web --rest` (default true) enables these routes.
- `tuning.requestTimeout`, `tuning.sessionTimeout`, `tuning.unsafeSharedSession`.

## Constraints

- Edit `korrel8r-openapi.yaml`, run `make generate` to regenerate `pkg/api/gen-openapi.go` and `pkg/rest/gen-openapi.go`, and test both `pkg/api` and `pkg/rest`.
- `x-korrel8r-version` in the OpenAPI info section tracks the release version.
- Empty list responses MUST be `[]`, not `null`.
- The server implementation uses the Go standard library `net/http` mux, not a web framework (commit 29ee4c3c).
