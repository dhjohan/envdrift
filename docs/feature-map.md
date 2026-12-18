# Feature map & observable proof

Index of EnvDrift's externally reachable entry points, the observable behavior each
must satisfy (proof criteria), and the `scripts/verify` probe that asserts it against
the **compiled binary**. The frozen behavioral contract — value states, finding IDs,
exit-code precedence — lives in [behavior.md](behavior.md); this maps entry points to
their *executable* proof rather than restating the contract.

Run them all: `make verify` (Unix) or `scripts/verify.ps1` (Windows). Every probe also
fails if the captured output contains a panic/stack trace (`panic:` or `goroutine … [`).

| Entry point | Observable proof criteria | Verify probe |
|---|---|---|
| `envdrift version` | exit `0`; prints `envdrift version` | `version prints its version` |
| `envdrift help` / `-h` / `--help` | exit `0`; prints `Usage:` | `help prints usage` |
| `envdrift profiles` | exit `0`; lists `docker-cli`, `compose`, `node-dotenv`, `python-dotenv` | `profiles lists all four` |
| `envdrift check <file\|->` (clean) | exit `0`; deterministic report | `clean comparison exits 0` |
| `check` with base-env value drift | exit `1`; finding `ENV_VALUE_DRIFT` | `value drift exits 1` |
| `check` invalid UTF-8 | exit `3`; `ENV_ANALYSIS_INCOMPLETE` | `incomplete analysis exits 3` |
| `check` config error (`--max-bytes 0`) | exit `2` | `config error exits 2` |
| `check` universal rejection | exit `4` | `universal rejection exits 4` |
| `check` universal rejection (text) | exit `4`; sanitized per-profile diagnostics under `diagnostics:` | `universal rejection text shows diagnostics` |
| `check --profiles <all four>` | all four adapters wired; exit `0` | `all four profiles compare clean` |
| `check` default redaction | no raw value; `string(len=…)` | `redaction hides secret by default` |
| `check --show-values` | reveals the concrete value | `show-values reveals secret` |
| `check --out FILE --format json` | exit `0`; file contains `schemaVersion`; stdout empty | `out writes report file and keeps stdout empty` |
| `check --out - --format json` | exit `0`; JSON report written to stdout | `out dash writes report to stdout` |
| `check … --format json` | output parses as JSON | `json output is valid` |
| `check -` (stdin) | reads input from stdin; exit `0`, `0 findings` | `stdin input works (check -)` |
| `check --format sarif` | exit `0`; parses as JSON; `"version":"2.1.0"`, driver `"name":"envdrift"` | `sarif output is SARIF 2.1.0` |
| SARIF `artifactLocation` URIs | percent-escaped relative references (`./`-prefixed when the first segment has a colon), `file:///` for drive-letter paths, `file://host/share` for UNC, no `locations` for stdin | unit tests (`internal/report` SARIF tests); no e2e probe — scheme-like relative paths are not portable as filenames |
| `check --format json --pretty` | exit `0`; indented multi-line output that parses | `pretty json is indented and parses` |
| `check --fail-on never` (drift input) | exit `0` despite `ENV_VALUE_DRIFT` in report | `fail-on never exits 0 on drift` |
| `check --only-key KEY` | findings filtered to KEY; none match → exit `0`, `0 findings` | `only-key filters findings` |
| `check --ignore RULE:KEY` | suppressed finding shown as `(ignored)`; exit `0` | `ignore suppresses a finding` |
| `check --ignore RULE:` (file-level) | empty key suppresses file-level finding; exit `0` | `ignore suppresses file-level finding with empty key` |
| `check --ignore RULE:KEY` (file-level) | non-empty key is a config error; exit `2` | `ignore rejects a non-empty key for a file-level rule` |
| `check` real-world compose scenario | exit `1`; `ENV_PARSE_ACCEPTANCE_DRIFT`; secret not shown | `realworld compose scenario surfaces acceptance drift` |
| `check` real-world CI interpolation scenario | exit `1`; `ENV_VALUE_DRIFT`; base values not shown | `realworld ci scenario surfaces interpolation drift` |
| `check` real-world Node app scenario | exit `1`; `ENV_KEY_PRESENCE_DRIFT` | `realworld node scenario surfaces presence drift` |
| `check` real-world BOM+CRLF multiline scenario | exit `1`; `ENV_VALUE_DRIFT` | `realworld multiline+unicode scenario` |
| `check` real-world shell payloads | values treated as data; exit `0` with `--fail-on never` | `realworld payload scenario never executes` |
| `check` real-world determinism | byte-identical JSON across runs | `realworld scenario output is byte-identical across runs` |

Keep this in sync with the `scripts/verify.*` probes: a stale claim surfaces when its
probe fails (the probes run against the real binary on every PR via the informational
`verify` CI job).