# Domain Model

The core abstractions every domain implements, and the contracts that the engine, rules and APIs depend on. A **domain** is one kind of signal or resource, with its own query language and store type. The domain model is independent of any particular domain.

## Behavioral Rules

### Names and string forms

1. A class has the fully qualified name `DOMAIN:CLASS`. A query has the fully qualified string form `DOMAIN:CLASS:DATA`, where DATA is the domain-specific selector.
2. Domain and class labels match `[^:\s<>#%{}|^\[\]]+`. Splitting a query string uses the first two `:` characters. Everything after the second `:` is DATA, and may contain `:`.
3. A query's string form MUST round-trip: parsing `q.String()` yields an equal query. Normalization is allowed. For example, the console normalizes the view query string before storing it.
4. Parsing an unknown domain returns a "domain not found" error. Parsing an unknown class returns a "class not found: DOMAIN: CLASS" error.
5. Queries are interned by the engine: parsing the same query string twice yields the identical query value.

### Domain

6. A domain has a unique name, a description, and a short summary that is the first sentence or line of the description. The description is the domain's user documentation and is returned by `help`.
7. `Classes()` lists the known classes. A domain may return nil if the class list is only discoverable from a store.
8. `Class(name)` returns nil for an unknown class. It does not return an error.
9. `Store(config)` creates a store client from a store configuration map (`what/configuration.md`). Each domain defines its own configuration keys.
10. A domain may be a **growing domain**: it adds classes at runtime and exposes a monotonically increasing class version. Classes are never removed. The engine rebuilds its rule graph when the version changes (`what/rules.md` rule 14).
11. A domain may contribute template functions, which become available in all rule, status-rule and store-configuration templates.

### Class

12. Class values are comparable, and identify a set of objects that share a schema, and so a decoder. Domains whose objects all share a schema have a single class. Examples are `metric:metric`, `alert:alert` and `trace:span`.
13. `Unmarshal(json)` decodes a JSON object of the class. This is used to accept serialized start objects through the APIs.
14. Optional: a class may provide an **ID** for each object. Results of an ID-providing class are de-duplicated by ID. Results of a class without IDs keep every appended object.
15. Optional: a class may provide a **preview**, a one-line human summary of an object.

### Query

16. Query values are comparable, and belong to exactly one class. A query can only be executed by a store of its class's domain.

### Store

17. `Get(ctx, query, constraint, appender)` appends the selected objects to the appender.
18. A "not found" condition MUST produce an empty result, not an error.
19. When a constraint is supplied, the store returns only objects that satisfy it, as far as the store is able to filter. That includes `limit` per query and the `start`/`end` time window.
20. A store MUST honor context cancellation and deadlines.
21. Several stores may be configured for one domain. A query on that domain is sent to all of them and their results are concatenated. The query succeeds if any store succeeds. It fails only if all stores fail, and the error lists every distinct store error.

### Object

22. An object is any JSON-marshalable value. Rules and templates access objects through their Go representation. Field naming in templates therefore depends on the domain: k8s objects use lowercase JSON field names, and alert objects use capitalized Go field names.

### Rule

23. A rule has a unique name, one or more start classes all in a single domain, and one or more goal classes all in a single domain. Its start and goal domains may differ.
24. Applying a rule to a start object returns zero or more goal queries. A rule that returns no queries, or a blank result, "does not apply" to that object. That is not an error.

### Constraint

25. A constraint has the following fields. A server-side tuning limit caps the corresponding request limit (`what/correlation-search.md`).
    - `limit`: maximum objects per query.
    - `queryLimit`: maximum queries per class during traversal. Zero or omitted means unlimited.
    - `totalLimit`: maximum unique objects retained per traversal.
    - `totalQueryLimit`: maximum unique queries accepted per traversal.
    - `start` / `end`: an RFC 3339 time window.
26. Defaults: `end` = now. `start` = `end` − 1 hour. A `limit`, `queryLimit`, `totalLimit` or `totalQueryLimit` that is zero or omitted means unlimited.
27. An object whose timestamp is zero or unknown is never excluded by the time window.

## Constraints

- Domain implementations are Go packages registered at compile time. Adding a domain requires code changes. There is no plugin loading.
- Classes, queries and rules MUST be comparable Go values, because they are used as map keys throughout the engine and graph.
- The `korrel8r` core package (`pkg/korrel8r`) must not depend on any domain, engine, or server package.
