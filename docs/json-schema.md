# JSON Report Schema v1

The machine-readable schema lives at
[`schemas/report.schema.json`](../schemas/report.schema.json) (JSON Schema
draft 2020-12, `$id` `https://envdrift.dev/schemas/report.schema.v1.json`).

## Versioning policy

- `schemaVersion` is `1` and frozen for v0.1.
- Changes within v0.1 must be **additive and backward compatible** (new optional
  properties only).
- Breaking changes require a new schema version; certified behavior must not
  change unintentionally.
- JSON output is validated against this schema in CI.

## Top-level shape

| Field | Meaning |
|---|---|
| `schemaVersion` | always `1` |
| `tool` | `{name: "envdrift", version: string}` |
| `input` | `source` (path or `"-"`), `digestSha256` of the exact bytes (empty when analysis was incomplete before hashing), `sizeBytes` (true file size, or bytes read for stdin), `encoding` (`utf-8` / `utf-8-bom` / `unknown` for invalid UTF-8), `lineEnding` (`lf` / `crlf` / `cr` / `mixed`) |
| `options` | effective options: selected `profiles`, `format`, `showValues`, `failOn`, `onlyKey`, `ignore[]` (`RULE_ID:KEY`; the CLI requires empty `KEY` for file-level rules and non-empty `KEY` for key-level rules; the schema accepts both for compatibility), `baseEnvProvided`, `baseEnvKeyCount` |
| `profiles` | per-profile outcome: `id`, pinned `release` + `commit`, `accepted`, `keyCount`, sanitized `diagnostic` |
| `findings` | array of findings (see below) |
| `summary` | `findingCount`, `ignoredCount`, `byRuleId`, `exitCode` |

## Findings

Each finding has:

- `ruleId` — one of the five contract IDs (`ENV_PARSE_ACCEPTANCE_DRIFT`,
  `ENV_KEY_PRESENCE_DRIFT`, `ENV_NULLNESS_DRIFT`, `ENV_VALUE_DRIFT`,
  `ENV_ANALYSIS_INCOMPLETE`).
- `key` — the affected key, or `null` for file-level findings.
- `profiles` — per-profile outcome for that key: `state` (`missing` / `null` /
  `empty` / `string`), optional `accepted` (acceptance-drift findings), and for
  `string` state either `valueLength` (default, redacted) or `value`
  (JSON-escaped, only with `--show-values`).
- `ignored` — whether the finding was suppressed by `--ignore` / `--only-key`.
- `detail` — sanitized description; never contains raw values or source lines.

## SARIF

`--format sarif` emits SARIF 2.1.0 with the five stable rule definitions
(sorted by ID), results for non-ignored findings only, sanitized messages
(states and value lengths, never values or snippets), and `artifactLocation`
URIs only (no regions unless a location is proven, which v0.1 does not do).
Input paths are percent-escaped URI references (Windows drive paths use
`file:///`); stdin (`-`) results omit `locations`. `runs[0].properties.exitCode`
mirrors the process exit code. Output is deterministic and byte-identical across
runs.

## Determinism and redaction rules

- Reports contain **no timestamps**; identical inputs and options produce
  byte-identical JSON.
- Default (redacted) output never contains concrete values — only states and
  value lengths. `value` appears only when `options.showValues` is true.
- Control characters in values are structurally escaped by JSON encoding and
  never emitted raw.
