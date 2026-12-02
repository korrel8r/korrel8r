# 0001. Compiled quickrules for built-in rules

- **Status:** Accepted
- **Date:** 2026-08-15
- **References:** commit 426e1575 "refactor: move all existing rules to quickrules"

## Context
Built-in correlation rules used to be YAML configuration rules written as Go `text/template`. They were parsed at startup, executed through reflection on every application, and had no type checking. A typo in a field access only showed up at runtime, as a rule that silently didn't apply. Rule application is on the hot path of every traversal.

## Decision
Move every built-in rule into `pkg/rules/quickrules/*.qtpl`, compiled with quicktemplate into type-checked Go. Each rule's metadata (name, start, goal) is a YAML annotation in the `.qtpl` source, and uses the same schema as configuration rules. YAML configuration rules remain fully supported for users. `etc/korrel8r/rules/all.yaml` is kept empty, as the include point for user rules.

## Consequences
- Rules are faster and type-safe, but changing a built-in rule needs `make generate` and a rebuild.
- Generated files (`*.qtpl.go`, `applyfuncs.go`) must never be hand-edited.
- The `_samples/` YAML files are historical reference only, and can drift from the compiled rules.
- Both rule kinds share helpers (`pkg/rules`) and semantics, including "panic or blank means does not apply".
