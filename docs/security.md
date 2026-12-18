# Security and Secret Safety

## Guarantees

- **No network access** at run time. The binary makes no outbound connections.
- **No telemetry.** Nothing is collected, counted, or transmitted.
- **No host-environment inheritance.** The base environment is empty unless
  explicitly provided via `--base-env` (a JSON file with string values only).
- **No shell execution.** Input content is never passed to a shell; backticks,
  `$(...)`, and similar payloads are inert data. CI includes fixtures proving
  this.
- **Pure-Go, self-contained binary** with no external runtime dependencies.

## Input handling

- Default input limit of 1 MiB (explicitly overridable); input is never
  truncated to produce a verdict.
- Only regular files or stdin are accepted; directories, FIFOs, and devices are
  rejected.
- Only valid UTF-8 (optionally with BOM) is analyzed; anything else is
  incomplete analysis (exit `3`), never a compatibility pass.

## Redaction

- Default reports expose **states and value lengths only** — no values, value
  previews, source snippets, or value hashes.
- `--show-values` opts into JSON-escaped concrete values and always prints a
  warning to stderr.
- Reader-produced values may contain control characters; they are preserved
  structurally in JSON output (escaped) and never printed raw to a terminal.
- Terminal escape sequences and upstream parser error messages are sanitized
  before being displayed.

## Output hygiene

- **Stream separation:** stdout contains only the requested report (text, JSON,
  or SARIF); text and JSON reports include sanitized per-profile parser
  diagnostics. Warnings and execution errors go to stderr. `--out FILE` leaves
  stdout empty; `--out -` writes the report to stdout.
- Report files are written atomically with restrictive permissions where the
  platform supports it.
- SARIF output contains findings and exact regions only when proven, and never
  secret-bearing snippets.

## Reporting vulnerabilities or bugs

Do **not** attach real dotenv files or real secrets to bug reports — reports may
embed parsed content when `--show-values` is used. Describe the construct
syntactically (e.g. "a double-quoted value containing `${VAR}`") and use a
synthetic fixture.

## Supply chain

- Upstream profiles are pinned to exact releases and commits
  (`profiles/manifest.json`); certification upgrades are explicit and reviewed.
- Releases are built from tagged source and publish SHA-256 checksums, the
  license, and third-party notices. Artifact provenance attestations are not
  yet published.
- CI uses only standard free public runners and no container registry.
