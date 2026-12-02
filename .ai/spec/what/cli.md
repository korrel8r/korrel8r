# Command Line Interface

The `korrel8r` executable: commands, global flags and exit behavior. The generated reference is in `doc/content/docs/reference/cmd/` (from `korrel8r doc markdown`). User guide: `doc/content/docs/command.md`.

## Behavioral Rules

### Global

1. Global flags:
   - `-c/--config FILE|URL`: defaults to `$KORREL8R_CONFIG`, then `/etc/korrel8r/korrel8r.yaml`.
   - `-v/--verbose N`: log levels 0–5 and 9.
   - `-o/--output FORMAT`.
   - `--otel-collector URL` and `--metric-file FILE`: metric export.
   - `--cpuprofile`, `--memprofile`, `--blockprofile`, `--mutexprofile`, `--trace`: profiling output files.
   - `--httpprofile`: pprof HTTP endpoints, for `web`.
2. A command failure prints the error to stderr and exits with status 1. A hidden `--panic` flag panics instead, for debugging.
3. Commands that run searches use the caller's kubeconfig credentials. There is no login step.

### Commands

4. Commands:

| Command | Behavior |
|---|---|
| `web` (alias `server`) | Runs the REST and MCP HTTP server (`what/rest-api.md`, `what/mcp.md`, `what/sessions-and-security.md`). `--spec FILE\|-` writes the OpenAPI spec and exits. |
| `mcp` | Runs the MCP server on stdio, with a single shared session. |
| `objects QUERY` (alias `get`) | Executes one query and prints the objects. |
| `neighbors` | Neighborhood search from `--query`/`--class`/`--object`, with `--depth` (default 2). |
| `goals GOAL...` | Goal search from the start flags to the goal classes. |
| `domains` | Lists domains with descriptions and store configs. |
| `list [DOMAIN]` | Lists domains, or the classes of DOMAIN. |
| `describe [DOMAIN]` | Prints domain documentation. |
| `stores [DOMAIN...]` | Lists the expanded store configurations and their error state. |
| `rules` | Lists rules. Filters: `--start`, `--goal`, `--name REGEXP`. `--long` shows classes. `--graph` writes GraphViz. |
| `template` | Applies a Go template (`--file` or `--template`) with the engine's template functions. |
| `version` | Prints the version. |
| `doc man DIR` / `doc markdown DIR` | Generates man pages or markdown. Hidden. |

5. Start flags (`neighbors`, `goals`): `-q/--query` (repeatable), `--class`, `--object` (repeatable serialized objects), and the graph options `--rules` and `--results`. There is no `--errors` flag; it was accepted but never implemented, and has been removed. [DONE: KI-1]
6. Constraint flags (`objects`, `neighbors`, `goals`):
   - `--limit`, `--query-limit`, `--total-limit`, `--total-query-limit`;
   - `--timeout`, which defaults to `tuning.requestTimeout`;
   - `--since` and `--until`, durations before now.
7. A truncated CLI search still prints the partial graph. Only non-truncation errors fail the command.

## Configuration Surface

- Environment: `KORREL8R_CONFIG`.
- Default config path: `/etc/korrel8r/korrel8r.yaml`.

## Constraints

- The CLI builds engines with all built-in domains, the `mock` domain, compiled quickrules and quickrule status rules, plus the loaded configuration and the memory guard. Library users who want the same behavior must assemble the same pieces (`how/engine.md`).
