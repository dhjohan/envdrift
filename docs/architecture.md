# Architecture

## Product promise

> **EnvDrift compares how four pinned dotenv implementations parse and resolve
> the same file, exposing configuration drift before deployment.**

v0.1 compares **library-level behavior**, not complete deployment behavior.

## Data flow

```
                  ┌─ Docker CLI adapter ─┐
Input bytes ──────┼─ Compose adapter ────┼──> Normalized outcomes
+ base environment├─ Node adapter ───────┤          │
                  └─ Python adapter ─────┘          ▼
                                            Deterministic comparator
                                                       │
                                     ┌─────────────────┬─────────────────┐
                                     ▼                 ▼                 ▼
                                   Text             JSON              SARIF
```

1. **Input loading** reads the file/stdin bytes once, validates UTF-8 and the
   size limit, and validates the `--base-env` JSON.
2. Each **adapter** independently parses the same bytes with its pinned
   upstream semantics and produces a normalized outcome (acceptance + key/value
   states + sanitized diagnostics).
3. The **comparator** computes the union of keys, compares acceptance, applies
   partial-parse quarantine, compares values exactly, and emits findings in a
   stable order.
4. **Reporters** render text, JSON (schema v1), or SARIF. stdout carries only
   the requested report; text and JSON include sanitized per-profile parser
   diagnostics, while warnings and execution errors go to stderr.

## Non-negotiable decisions

- Pure-Go, self-contained production binary.
- Independent adapters; **no shared universal dotenv parser**.
- Direct upstream Go implementations for Docker and Compose.
- Source-faithful, bug-compatible Node and Python ports.
- Real implementations are used as **CI oracles only**, never as production
  subprocesses.
- Exact upstream versions and options pinned per release (see
  [`profiles.md`](profiles.md) and `profiles/manifest.json`).
- Empty base environment and redacted reports by default.
- No network access, telemetry, host-environment inheritance, or shell execution.
- Four certified profiles are required for public v0.1.
- Correctness gates take precedence over the schedule.

## Repository layout

```
cmd/envdrift/        CLI entrypoint
internal/cli/        command dispatch, flags, exit codes
internal/core/       value states, findings, Profile interface, ProfileResult
internal/input/      input loading (UTF-8/size/line endings), base-env validation
internal/compare/    deterministic comparator + exit-code evaluation
internal/report/     text, JSON (schema v1), and SARIF renderers
internal/adapters/   per-profile adapters (dockercli, compose, nodedotenv, pythondotenv)
internal/version/    release version constant
profiles/            pinned profile manifest (embedded) + loader
oracle/              test-only oracle runners (separate Go module)
fixtures/            synthetic adversarial corpus + simulated base env
docs/                specifications and ADRs (docs/adr/)
schemas/             JSON schema v1 for reports
.github/workflows/   CI (format, vet, unit tests, builds) + oracle certification
```

## Dependency and execution boundaries

Dependencies flow in one direction; lower layers never import higher ones. The
only permitted project-internal edges are:

- `cmd/envdrift` → `internal/cli` (the only package the `main` package references)
- `internal/cli` → `internal/{adapters,compare,core,input,report}`, `profiles`, `internal/version`
- `internal/report`, `internal/compare` → `internal/core`
- `internal/adapters/<profile>` → `internal/core` only (each reader is feature-isolated)
- `internal/core`, `internal/version`, `profiles` → standard library only (pure leaves)

These boundaries are structural, not conventional:

- Go's `internal/` visibility rule forbids importing `internal/**` from outside
  the module, so the layering is enforced by the compiler.
- `oracle/` is a **separate Go module**; production code cannot reference it
  without adding it to the main module's dependency graph, so "the binary never
  imports the oracle" holds at build time.
- `cmd/envdrift/architecture_test.go` enforces the permitted-edge table above as
  a per-package import whitelist over production files: `cmd/envdrift` imports
  only `internal/cli`; `internal/cli` imports only the listed domain packages,
  adapters, `profiles`, and `internal/version`; `internal/report` and
  `internal/compare` import only `internal/core`; each adapter imports only
  `internal/core` and must stay wired to it; `internal/core`, `internal/input`,
  `internal/version`, and `profiles` import no project package. Any
  project-internal import outside that table fails `make check`.

## Oracles (test-only)

Golden semantic outcomes are produced only by the pinned upstream
implementations running in `oracle/` (separate Go module with locked
Node/Python/Go dependencies, explicit simulated base environment from
`fixtures/base-env.json`). The production binary never calls them. Committed
goldens live in `oracle/outcomes/golden.jsonl` and are verified reproducible by
`.github/workflows/oracle.yml` on Linux, macOS, and Windows. See
[oracle/README.md](../oracle/README.md) and ADR-0004.

## Architectural decision records

- [ADR-0001: Independent adapters](adr/0001-independent-adapters.md)
- [ADR-0002: Single-binary runtime](adr/0002-single-binary-runtime.md)
- [ADR-0003: Hermetic execution](adr/0003-hermetic-execution.md)
- [ADR-0004: Upstream-generated golden fixtures](adr/0004-upstream-golden-fixtures.md)
- [ADR-0005: Fail-closed unsupported behavior](adr/0005-fail-closed-unsupported-behavior.md)

## Determinism and hermeticity

- No timestamps, randomness, map-iteration order, or host state leaks into
  reports; repeated runs are byte-identical.
- No network, no telemetry, no reading of the host environment unless explicitly
  provided via `--base-env`, and no shell execution of input content.
