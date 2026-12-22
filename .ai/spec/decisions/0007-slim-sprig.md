# 0007. Use go-task/slim-sprig instead of Masterminds/sprig

- **Status:** Accepted
- **Date:** 2026-12-22
- **References:** commit b8399961; `pkg/engine/builder.go`

## Context
Template functions came from `Masterminds/sprig/v3`, which pulls in 9 modules (`mergo`, `goutils`, `xstrings`, `copystructure`, `reflectwalk`, `decimal`, `cast`, `x/crypto`, `go-internal`). `go-task/slim-sprig/v3`, a fork without those dependencies, was already in the build through ginkgo.

## Decision
`pkg/engine/builder.go` uses `slim-sprig`'s `TxtFuncMap()`. Sprig's crypto, network, uuid and semver functions are not available. None are used by shipped rules.

## Consequences
- 9 fewer modules compiled into the build.
- Configuration rules that use removed functions fail at load time.
- Documentation refers to Slim-Sprig.
