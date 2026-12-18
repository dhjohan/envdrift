# Behavioral Contract (frozen for v0.1)

This document is the normative behavioral specification. The implementation
must conform to it; the certification suite exists to prove conformance.

## Value states

Every key observed by a reader is classified into exactly one state:

| State | Meaning | Example |
|---|---|---|
| `missing` | the reader did not return the key | key absent from the result map |
| `null` | the reader returned the key without a value | Python's `None` |
| `empty` | the reader returned `""` | `KEY=` |
| `string` | the reader returned a concrete value | `KEY=value` |

Concrete values are compared **exactly**. EnvDrift must not trim,
Unicode-normalize, case-fold, newline-normalize, or apply truthiness conversion
to values.

## Parse outcomes

- **Accepted** profiles participate in full key/value comparison.
- A **rejected or partial** parse contributes only acceptance and diagnostic
  information. Partial maps are quarantined: they must not generate
  missing-key or value-drift findings.
- Rejected or incomplete profiles include a sanitized diagnostic in text and
  JSON reports; diagnostics never contain raw values or source snippets.
- Mixed reader acceptance produces `ENV_PARSE_ACCEPTANCE_DRIFT`.
- Different error wording alone is **not** drift.
- Universal rejection (every selected reader rejects the input) is invalid
  input — exit code `4` — not proof of compatibility.

## Finding IDs

These IDs are part of the machine-output compatibility contract:

| Rule ID | Level | Meaning |
|---|---|---|
| `ENV_PARSE_ACCEPTANCE_DRIFT` | file | selected readers disagree on whether the input parses |
| `ENV_KEY_PRESENCE_DRIFT` | key | a key is present for some readers, missing for others |
| `ENV_NULLNESS_DRIFT` | key | a key is null for some readers and non-null for others |
| `ENV_VALUE_DRIFT` | key | concrete values differ exactly |
| `ENV_ANALYSIS_INCOMPLETE` | file | input or environment could not be analyzed to the certified envelope |

## Exit-code precedence

```
2  execution, CLI, I/O, configuration, or internal error
→ 3 incomplete or uncertified analysis
→ 1 non-ignored drift
→ 4 every selected reader rejected the input
→ 0 complete comparison with no non-ignored drift
```

`--fail-on never` suppresses only exit `1`. It can never suppress `2`, `3`, or
`4`.

## Input contract

- Accept a regular file or stdin (`-`).
- Support valid UTF-8, UTF-8 BOM, LF, CRLF, and CR line endings.
- Invalid or uncertified encodings produce incomplete analysis (exit `3`), never
  a compatibility pass.
- Default input limit: **1 MiB**, explicitly overridable by the user.
- Reports record the true byte size of regular-file input; for stdin they record
  bytes read (at most `max-bytes + 1` when oversized).
- Never truncate input or findings to produce a verdict.
- Reject directories, FIFOs, devices, and implicit recursive discovery.

## Base-environment contract (`--base-env`)

`--base-env` accepts a path to a JSON object containing **only string values**:

```json
{
  "HOST": "localhost",
  "EMPTY": ""
}
```

- An absent property means unset.
- `""` means set but empty.
- No `null` values, no host inheritance, no interpolation inside the JSON file.
- Reject empty keys, keys containing `=` or NUL, and values containing NUL.
- The base-env file is limited to **1 MiB**; larger files are rejected as a
  config error (exit `2`).
- Reader-produced values may contain control characters; they are preserved
  structurally and never printed raw.

## Filtering contract

- `--only-key KEY` narrows reported findings to one key.
- `--ignore RULE_ID:KEY` suppresses one intentional finding. `KEY` is empty for
  file-level findings (for example `ENV_PARSE_ACCEPTANCE_DRIFT:`); a non-empty
  key is rejected for those rules, and key-level rules require a non-empty key.
- Both operate **after complete parsing and expansion**. Neither changes the
  input, the base environment, or interpolation dependencies.
- Suppressions cannot hide execution errors, incomplete analysis, or universal
  rejection.

## Redaction policy

- Default output exposes states and documented value lengths only — no values,
  previews, source snippets, or value hashes.
- `--show-values` emits JSON-escaped values and prints a warning to stderr.
- Terminal control characters and upstream error messages are sanitized before
  output.

## Output contract

- Reports go to stdout by default. `--out FILE` writes the report atomically
  and leaves stdout empty; `--out -` writes the report to stdout.
- stdout contains only the requested report. Text and JSON reports include
  sanitized per-profile parser diagnostics. Warnings and execution errors go to
  stderr.

## Determinism

Identical inputs and options produce byte-identical reports. Reports contain no
timestamps. Findings are emitted in a stable order (by rule ID, then key).
