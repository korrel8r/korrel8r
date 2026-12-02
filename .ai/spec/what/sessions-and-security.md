# Sessions and Security

Authentication, per-user session isolation, credential forwarding to stores, TLS, and the browser↔agent console bridge. User reference: `doc/content/docs/security.md` and `doc/content/docs/reference/user-access.md`.

## Behavioral Rules

### Authorization model

1. Korrel8r has no user database, permission model, or access rules of its own. Authorization is delegated entirely to each back-end store and the Kubernetes API, using the caller's own credentials.
2. Outgoing requests to cluster stores and the Kubernetes API carry the caller's bearer token, taken from the incoming request context. When there is no caller token (CLI, stdio MCP), korrel8r's own kubeconfig or in-cluster credentials apply.

### Authentication (server mode)

3. Clients send `Authorization: Bearer <token>` on every REST and MCP request.
4. The server resolves the token to a username through the Kubernetes `TokenReview` API, using **korrel8r's own** service account. The UID is used when the username is empty. Results are cached per token for 5 minutes.
5. Missing token, unauthenticated token, TokenReview failure, or no username/UID → 401.
6. At startup the server probes TokenReview permission. If its service account is **forbidden** to create TokenReviews, startup fails with a message suggesting `--unsafe-shared-session`.
7. `--unsafe-shared-session`, or `tuning.unsafeSharedSession: true`, disables authentication and uses one shared session for all requests. This is for development and testing only.

### Sessions

8. Sessions are keyed by **username**, not by token. (The `Session.ID` doc comment is stale. [PLANNED: KI-6]) One user with several tokens shares a session. Different users never share one.
9. Each session has its own engine, built from the same configuration, together with its own store connections, rule-graph state and console state.
10. Concurrent first requests for the same user create exactly one session. If session creation fails, the next request retries.
11. With `tuning.sessionTimeout` > 0, sessions idle longer than the timeout are discarded. Cleanup runs opportunistically during requests, at most once per timeout interval, so idle sessions may persist longer on an idle server.
12. The memory-pressure guard is process-wide and covers searches in every session.
13. The stdio MCP server and the CLI use a single session with no authentication.

### Console bridge

14. The browser (the OpenShift console troubleshooting panel) and an AI agent coordinate through the same session. The browser and agent must authenticate as the same user. They do not have to use the same token.
15. The browser reports state with `PUT /console` and listens with `GET /console/events` (SSE). The agent reads the state with `get_console` and pushes display requests with `show_in_console`.
16. Shared console data contains only validated query strings and search parameters, never primary signal data. The agent can only ask the browser to switch to one of a known set of views. There is no URL injection or arbitrary action.

### TLS

17. `korrel8r web --https ADDR --cert FILE --key FILE` serves TLS. Both cert and key are required with `--https`, and neither is allowed with `--http`.
18. `--tls-min-version`, `--tls-cipher-suites` and `--tls-curves` constrain TLS, and are rejected with `--http`. `--http` and `--https` are mutually exclusive. With neither, the server listens on `:8080` over HTTP.
19. Store TLS trust is configured per store with `certificateAuthority` (`what/domains.md` rule 2).

### Unauthenticated surfaces

20. `GET /metrics` is not authenticated.
21. pprof endpoints (`--httpprofile`) are off by default, and go through the session middleware when enabled.

## Configuration Surface

- Flags: `--http`, `--https`, `--cert`, `--key`, `--tls-min-version`, `--tls-cipher-suites`, `--tls-curves`, `--unsafe-shared-session`, `--rest`, `--mcp`, `--httpprofile`.
- Tuning: `sessionTimeout`, `unsafeSharedSession`, `requestTimeout`.
- RBAC for korrel8r's service account: `create` on `tokenreviews.authentication.k8s.io`, plus `list`/`watch` on CRDs for the k8s CRD watch.

## Constraints

The maintainers have confirmed these constraints:

- Never log or return bearer tokens. Session IDs are usernames.
- Never use korrel8r's own service-account credentials to query stores on behalf of an authenticated caller. That would bypass the caller's RBAC. The only privileged call is TokenReview.
