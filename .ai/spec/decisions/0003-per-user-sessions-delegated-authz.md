# 0003. Per-user sessions with delegated authorization

- **Status:** Accepted
- **References:** `pkg/session`, `pkg/tokenreview`, `doc/content/docs/security.md`, `doc/content/docs/reference/user-access.md`

## Context
Korrel8r is a multi-user cluster service that reads data protected by Kubernetes RBAC and by the tenancy layers in OpenShift monitoring and logging. Building its own permission model would duplicate, and risk contradicting, the back ends' authorization. Users also need isolated state, for example console coordination between a browser and an AI agent.

## Decision
- Korrel8r has no authorization model of its own. Each request's bearer token is forwarded to every store and to the Kubernetes API, and the back ends enforce access.
- For Prometheus and Alertmanager, a SelfSubjectAccessReview made as the caller chooses between the cluster port and the tenancy port.
- Sessions are keyed by the username that TokenReview resolves, using korrel8r's own service account. Each session gets a separate engine.
- `--unsafe-shared-session` exists for development only.

## Consequences
- Users see exactly what their RBAC allows. Non-admin users must include namespaces in some queries.
- One user with several tokens shares a session. That is what makes console bridging work across the browser and agent tokens.
- Memory and startup cost grow with the number of concurrent users, because there is one engine per session. `sessionTimeout` bounds this.
- korrel8r's service account needs `create` on TokenReviews, or the server refuses to start.
- Confirmed constraints:
  - bearer tokens are never logged or returned (session IDs are usernames);
  - korrel8r's own service account is never used to query stores for an authenticated caller. The only privileged call it makes is TokenReview.
