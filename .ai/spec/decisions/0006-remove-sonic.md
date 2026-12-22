# 0006. Remove bytedance/sonic, use standard JSON

- **Status:** Accepted
- **Date:** 2026-12-22
- **References:** `internal/pkg/json`, `internal/pkg/yaml`

## Context
`bytedance/sonic` was used for JSON encoding and decoding. It adds 8 modules (`bytedance/gopkg`, `sonic/loader`, `cloudwego/base64x`, `klauspost/cpuid`, `twitchyliquid64/golang-asm`, `x/arch`), JIT and assembly code, and about 5 MB to the binary.

## Decision
`internal/pkg/json` wraps `encoding/json`, and `internal/pkg/yaml` wraps `sigs.k8s.io/yaml`. The wrappers remain as the single place to change the JSON implementation. Request bodies were already decoded with `encoding/json` (see `how/server-stack.md`).

## Evidence
Micro-benchmarks (Ryzen 7840HS): sonic marshals 2-3x faster and unmarshals 1.4-1.7x faster than `encoding/json`, but allocates more on unmarshal. End to end, no measurable difference:

| Test | sonic | std |
|---|---|---|
| CLI `neighbors -d 2` on a namespace, `--results` (mean of 5) | 1.98 s | 1.87 s |
| REST `/graphs/neighbors?results=true`, ~2 MB response, single request | 2.43 s | 2.66 s |
| REST, 40 requests at concurrency 8, throughput | 0.54-0.79 req/s | 0.57-0.73 req/s |
| Peak RSS (CLI / server) | 161 / 281 MB | 152 / 250 MB |

Time is dominated by store round-trips and the correlation search, not JSON.

## Consequences
- 8 fewer modules, a smaller binary, and no JIT or assembly dependencies. This helps non-amd64/arm64 and FIPS builds.
- Marshaling and unmarshaling in isolation is slower. If JSON becomes a bottleneck, restore sonic behind `internal/pkg/json` and add a superseding record.
