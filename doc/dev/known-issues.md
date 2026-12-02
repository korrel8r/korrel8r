# Known issues to review and fix

Problems found while writing the specs in `.ai/spec/`. Each item has a stable ID (KI-N). The specs mark the affected rules as `[PLANNED: KI-N]`. When an item is fixed:

1. update the spec rule to describe the new behavior;
2. change its marker to `[DONE: KI-N]`;
3. strike the item through here.

If an item moves to GitHub, replace its ID with the issue number in both places.

## ~~KI-1: `errors` graph option is accepted but ignored~~ (FIXED)

- **Where:** `options[errors]` in `korrel8r-openapi.yaml` (the `GraphOptions` parameter), and the `--errors` flag in `cmd/korrel8r/get.go`. Nothing in `pkg/rest` reads `GraphOptions.Errors`.
- **Behavior:** clients can ask for "non-fatal error messages", but never get any.
- **Fix options:**
  - implement it, by collecting rule and store errors during traversal and returning them in the graph; or
  - deprecate and remove the option and the flag.
- **Specs:** `what/rest-api.md` rule 3, `what/cli.md` rule 5.

## ~~KI-2: Store error state is never cleared~~ (FIXED)

- **Where:** `pkg/engine/stores.go`. `storeHolder.LastErr` and `ErrCount` are set in `recordErrorLH` and never reset.
- **Behavior:** after a store recovers, `GET /domains`, `korrel8r stores` and the MCP `list_domains` tool still report its old `error`, which looks like a current failure.
- **Fix options:** clear `LastErr` when the store is created or a query succeeds, and keep `ErrCount` as a cumulative counter. Alternatively, report the error only while the store is disconnected (`Store == nil`).
- **Specs:** `what/configuration.md` rule 10, `how/engine.md`.

## ~~KI-3: `queryLimit` is a soft cap and can be exceeded by one query~~ (FIXED)

- **Where:** `pkg/engine/traverse/traverse.go`. `nodeState.overLimit` checks `len(n.Queries) > limit` before the query runs, and `Queries.Set` is only called after `engine.Get` returns.
- **Behavior:**
  - the `>` comparison allows `limit+1` queries per class;
  - concurrent workers can all pass the check before any of them records its query, so more can run.

  The documentation says "Limit total number of queries per class".
- **Fix options:**
  - reserve a slot under the node lock before running the query, using `>=`; or
  - document the cap as approximate.
- **Specs:** `what/correlation-search.md` rule 16, `how/traversal.md`.

## ~~KI-4: Unknown rule domain is handled differently for quickrules and configuration rules~~ (FIXED)

- **Where:** `pkg/rules/quickrules/quickrules.go` (`classes` reports `domain:*` as a missing class), versus `pkg/engine/builder.go` (`ruleBuilder.classes` returns a fatal error).
- **Behavior:** a configuration rule that names an unregistered domain stops the engine from building. A compiled rule in the same situation is silently dropped.
- **Fix options:** pick one policy. Fatal is probably right for compiled rules, because the set of domains is fixed at build time. A test in `pkg/rules/quickrules` can enforce it. Then make both code paths behave the same way.
- **Specs:** `what/rules.md` rules 5–7, `how/rules-implementation.md`.

## ~~KI-5: MCP over HTTP runs the session/auth middleware twice per tool call~~ (FIXED)

- **Where:** `cmd/korrel8r/web.go`. `/mcp` is wrapped in `session.Middleware`, and the internal `mcpRouter` built by `rest.New` wraps every route in it again.
- **Behavior:** every tool call does the session lookup, the request-timeout setup and the TokenReview cache check twice. Each layer also applies `requestTimeout`.
- **Fix options:**
  - let the REST mux reuse a session that is already in the request context (`rest.API.session` already checks `session.FromContext`), and skip re-authentication; or
  - leave `/mcp` unwrapped and rely on the inner middleware. That would mean adding authentication for the MCP transport itself.
- **Specs:** `how/server-stack.md` (Implementation Notes).

## ~~KI-6: Stale doc comment on `Session.ID`~~ (FIXED)

- **Where:** `pkg/session/session.go`. The comment says the ID is "a username or hashed authorization token", but `poolManager` keys sessions by username only, and the shared session uses `""`.
- **Fix:** correct the comment.
- **Specs:** `what/sessions-and-security.md` rule 8.
