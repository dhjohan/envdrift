# EnvDrift

[![CI](https://github.com/dhjohan/EnvDrift/actions/workflows/ci.yml/badge.svg)](https://github.com/dhjohan/EnvDrift/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/dhjohan/EnvDrift)](https://github.com/dhjohan/EnvDrift/releases)
[![license](https://img.shields.io/github/license/dhjohan/EnvDrift)](LICENSE)
[![Marketplace](https://img.shields.io/badge/marketplace-envdrift-blue?logo=github)](https://github.com/marketplace/actions/envdrift)

![EnvDrift demo](docs/demo.gif)

EnvDrift compares how four pinned dotenv implementations parse the same file, exposing configuration drift before deployment — pure Go, no external runtimes.

## Why EnvDrift

Docker CLI `--env-file`, Compose, Node's `dotenv`, and Python's `python-dotenv` parse the same `.env` file differently — quoting, `$VAR` interpolation, escapes, and what counts as an error all vary — and that drift usually surfaces at deploy time. EnvDrift runs one file through all four implementations (each differential-certified against its pinned upstream oracle: [oracle/README.md](oracle/README.md)) and reports exactly where they diverge.

The binary is pure Go and hermetic — no Node/Python at runtime, no network, no telemetry, no shell execution. `envdrift check` produces deterministic output in three formats — text, JSON (schema v1), and SARIF 2.1.0 — with redaction on by default, sanitized parser diagnostics in text/JSON reports, warnings/errors on stderr, and atomic `--out` writes (`--out -` for stdout).

## Quick start

With `envdrift` on your `PATH` (see [Install](#install)). POSIX shell; on Windows use WSL or Git Bash. A CI-shaped `.env` (synthetic values only):

```sh
cat > ci.env <<'EOF'
IMAGE_NAME=${IMAGE_TAG}
REGISTRY=${REGISTRY:-registry.internal}
REF=refs/heads/main
DEFAULTED=${MISSING_KEY:-fallback}
ESCAPED_DOLLAR=\$HOME
EOF

cat > base.json <<'EOF'
{"IMAGE_TAG":"1.4.2","REGISTRY":"registry.internal","MISSING_KEY":""}
EOF
```

One file, four readers. By default the report shows **states and value lengths only** — never raw values:

```sh
$ envdrift check ci.env --base-env base.json
envdrift 0.1.5
ENV_VALUE_DRIFT DEFAULTED
  compose=string(len=8)
  docker-cli=string(len=24)
  node-dotenv=string(len=24)
  python-dotenv=empty
  Key values differ across accepted profiles.
ENV_VALUE_DRIFT ESCAPED_DOLLAR
  compose=string(len=1)
  docker-cli=string(len=6)
  node-dotenv=string(len=6)
  python-dotenv=string(len=6)
  Key values differ across accepted profiles.
ENV_VALUE_DRIFT IMAGE_NAME
  compose=string(len=5)
  docker-cli=string(len=12)
  node-dotenv=string(len=12)
  python-dotenv=string(len=5)
  Key values differ across accepted profiles.
ENV_VALUE_DRIFT REGISTRY
  compose=string(len=17)
  docker-cli=string(len=30)
  node-dotenv=string(len=30)
  python-dotenv=string(len=17)
  Key values differ across accepted profiles.
4 findings (0 ignored), exit 1
```

`--show-values` opts into concrete values (a secret warning goes to stderr) — here narrowed to one key with `--only-key`:

```sh
$ envdrift check ci.env --base-env base.json --show-values --only-key IMAGE_NAME
envdrift 0.1.5
ENV_VALUE_DRIFT IMAGE_NAME
  compose=string("1.4.2")
  docker-cli=string("${IMAGE_TAG}")
  node-dotenv=string("${IMAGE_TAG}")
  python-dotenv=string("1.4.2")
  Key values differ across accepted profiles.
1 findings (0 ignored), exit 1
envdrift: warning: --show-values is enabled; the report may contain secrets
```

Three lessons from one file:

- **Interpolation splits the field** — Compose and `python-dotenv` expand `${VAR}` (so `IMAGE_NAME` is `1.4.2`); Node `dotenv` and Docker CLI pass it through literally (`${IMAGE_TAG}`).
- **Empty is not unset** — with `MISSING_KEY=""` present, Compose still uses the fallback (`fallback`, 8 chars) while `python-dotenv` yields an empty value.
- **Escape handling differs** — `\$HOME` reads as a single `\` in Compose, and as literal `\$HOME` (6 chars) in the other three.

Exit `1` is the drift verdict, exactly what you want in CI; `--fail-on never` turns the tool into a pure reporter (`exit 0` on drift).

## Install

Three install paths — only the last one needs a Go toolchain. Whichever you pick, confirm with `envdrift version`.

### GitHub Action

Add a step to any workflow; the job needs no Go toolchain. The Action (pinned by commit SHA) downloads the pinned release binary and runs it — a non-zero exit fails the step. All inputs, outputs, and SARIF upload: [Real-world usage](#real-world-usage).

```yaml
name: env-drift
on: [push, pull_request]
jobs:
  envdrift:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
      - uses: dhjohan/EnvDrift@dba6adac66c614524b70e0e9d0bef2695f0bc53c # v0.1.5
        with:
          path: .env.example   # the dotenv file to compare
```

### Prebuilt binary

Download for your platform from the [releases page](https://github.com/dhjohan/EnvDrift/releases) — Linux, macOS, and Windows (amd64, arm64) — verify against the published `SHA256SUMS`, and run (on macOS, use `shasum -a 256 -c SHA256SUMS`):

```sh
# Linux amd64 shown; swap os_arch for your platform (windows assets end in .exe):
curl -LO https://github.com/dhjohan/EnvDrift/releases/download/v0.1.5/envdrift_v0.1.5_linux_amd64
curl -LO https://github.com/dhjohan/EnvDrift/releases/download/v0.1.5/SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS          # verifies the download
chmod +x envdrift_v0.1.5_linux_amd64
./envdrift_v0.1.5_linux_amd64 version              # envdrift version 0.1.5
```

Release binaries report the tagged version. Each release also attaches `LICENSE` and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

### Go toolchain

For `go install` or building from source; needs the Go version declared in [go.mod](go.mod) (currently Go 1.26.11+):

```sh
# Install the tagged release as $GOPATH/bin/envdrift (use @latest for the newest):
go install github.com/dhjohan/EnvDrift/cmd/envdrift@v0.1.5
envdrift version                                 # envdrift version 0.1.5

# Or build from a clone of the repo:
git clone https://github.com/dhjohan/EnvDrift.git
cd EnvDrift
go build -o bin/envdrift ./cmd/envdrift          # on Windows the output is bin\envdrift
./bin/envdrift version    # reports the VCS-stamped version (for example 0.1.5+dirty)
```

The CLI links only the pinned upstream Go parsers and their small dependency set (see [go.mod](go.mod)); third-party licenses: [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## Usage

```sh
envdrift version                                 # print the version
envdrift profiles                                # list the four profiles and pinned upstream versions
envdrift check .env                              # compare .env across all four profiles
envdrift check -                                 # read the env file from stdin
envdrift check .env --profiles docker-cli,compose # compare a subset
envdrift check .env --base-env base.json         # supply a simulated base environment (JSON object of strings)
```

Reports are redacted by default — **states and value lengths only**, never raw values; `--show-values` opts in (see the [demo](#quick-start)).

### `check` flags

| Flag | Meaning |
|---|---|
| `--profiles a,b,c` | which profiles to compare (default: all four) |
| `--format text\|json\|sarif` | output format (default `text`) |
| `--out FILE` | write the report to `FILE` atomically instead of stdout (`-` means stdout) |
| `--base-env FILE` | JSON object of string values used as the base environment |
| `--only-key KEY` | report findings for one key only |
| `--ignore RULE_ID:KEY` | suppress one intentional finding (repeatable; leave `KEY` empty for file-level findings, which reject a non-empty key) |
| `--show-values` | include concrete values (redaction off) |
| `--fail-on drift\|never` | exit `1` on drift, or never (default `drift`) |
| `--pretty` | pretty-print JSON/SARIF |
| `--max-bytes N` | input size limit (default 1048576) |

## Exit codes

| Code | Meaning |
|---|---|
| `0` | complete comparison with no non-ignored drift |
| `1` | non-ignored drift found |
| `2` | execution, CLI, I/O, configuration, or internal error |
| `3` | incomplete or uncertified analysis |
| `4` | every selected reader rejected the input |

Precedence: `2 → 3 → 1 → 4 → 0`. `--fail-on never` suppresses only exit `1`. Full contract: [docs/behavior.md](docs/behavior.md).

## Certified profiles (pinned)

| Profile | Upstream | Release |
|---|---|---|
| `docker-cli` | docker/cli `pkg/kvfile` | v29.10.1 |
| `compose` | compose-spec/compose-go `dotenv` | v2.17.0 |
| `node-dotenv` | motdotla/dotenv (default `parse()`) | v18.0.10 |
| `python-dotenv` | theskumar/python-dotenv `dotenv_values(interpolate=True)` | v1.2.4 |

Exact commits, APIs, licenses, and known limitations: [profiles/manifest.json](profiles/manifest.json) and [docs/profiles.md](docs/profiles.md).

**Scope:** EnvDrift compares the certified parser APIs above — not full runtime behavior or Compose YAML resolution. A clean result (exit `0`) applies only to the selected `--profiles` and the supplied `--base-env`; incomplete or uncertified analysis is reported as exit `3`, never treated as compatibility.

## Real-world usage

EnvDrift is a CI gate against a repository's own `.env.example`. The CLI performs no network access, needs no credentials, never inherits the host environment, and never stores the file. (The GitHub Action below requires network access only to download the selected release binary and its checksums.)

```sh
envdrift check .env.example --format sarif --out env-drift.sarif
echo "exit: $?"    # 0 no drift, 1 drift, 3 incomplete, 4 all rejected, 2 error

# with a simulated base environment (JSON object of strings) for ${VAR} interpolation:
envdrift check .env.example --base-env base.json --format text
```

GitHub Actions: any non-zero exit fails the build, while the SARIF report uploads to Code Scanning (PR annotations and the Security tab) and to the artifact store regardless of the verdict. The Action is pinned to a commit SHA, and the CLI binary it downloads is version-pinned to a release tag and checksum-verified against `SHA256SUMS`. Reserve `@latest` for local experimentation.

Use the [GitHub Action](https://github.com/marketplace/actions/envdrift) — no Go toolchain in the job:

```yaml
name: env-drift
on: [push, pull_request]
permissions:
  contents: read
  security-events: write  # required by upload-sarif
jobs:
  envdrift:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
      - uses: dhjohan/EnvDrift@dba6adac66c614524b70e0e9d0bef2695f0bc53c # v0.1.5
        id: drift
        with:
          path: .env.example
          format: sarif
          out: env-drift.sarif
      - uses: actions/upload-artifact@ea165f8d65b6e75b540449e92b4886f43607fa02 # v4
        if: always()
        with:
          name: env-drift.sarif
          path: env-drift.sarif
      - name: upload SARIF to Code Scanning
        uses: github/codeql-action/upload-sarif@e0e3dcbcfb87d699a50135fa81515a2f98d6cb3a # v3.39.5
        if: always()
        with:
          sarif_file: env-drift.sarif
      - name: report verdict
        if: always()
        run: |
          echo "exit code: ${{ steps.drift.outputs.exit-code }}"
          echo "drift: ${{ steps.drift.outputs.drift }}"
```

Inputs mirror the CLI: `path` (required), `base-env`, `profiles`, `format`, `out`, `fail-on`, `show-values`, `version` (CLI release the Action downloads, default `v0.1.5`), `token` (private repos only). Outputs: `exit-code` and `drift` (`true` on exit 1). Pin `uses:` to a commit SHA to pin the Action; override `version` only to test a different CLI release.

Or bring your own toolchain (`go install` in a step):

```yaml
      - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with:
          go-version-file: go.mod
      - name: compare certified profiles
        run: go install github.com/dhjohan/EnvDrift/cmd/envdrift@v0.1.5 && envdrift check .env.example --format sarif --out env-drift.sarif
```

pre-commit — the same gate as a local hook (needs `envdrift` on your `PATH`, see [Install](#install); manifest: [.pre-commit-hooks.yaml](.pre-commit-hooks.yaml)):

```yaml
# .pre-commit-config.yaml
repos:
  - repo: https://github.com/dhjohan/EnvDrift
    rev: dba6adac66c614524b70e0e9d0bef2695f0bc53c  # v0.1.5
    hooks:
      - id: envdrift
```

To see EnvDrift applied to realistic files: `fixtures/realworld/` ([documented](fixtures/realworld/README.md)).

## Docs

- [docs/behavior.md](docs/behavior.md) — frozen contract: value states, finding IDs, exit codes, filtering, redaction
- [docs/profiles.md](docs/profiles.md) — certified pins, APIs, and limitations
- [docs/architecture.md](docs/architecture.md) — components and dependency boundaries
- [docs/json-schema.md](docs/json-schema.md) — report schema (v1)
- [docs/security.md](docs/security.md) — hermeticity and secret safety
- [docs/upstream-refresh.md](docs/upstream-refresh.md) — moving a certified upstream pin
- [oracle/README.md](oracle/README.md) — pinned oracle runners and golden outcomes (test-only tooling)
- [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) — third-party licenses shipped in a release
- [SECURITY.md](SECURITY.md) — security policy and private vulnerability reporting
- [docs/demo.tape](docs/demo.tape) — vhs script rendering the demo GIF above (`vhs docs/demo.tape`)

## Build and test

```sh
go test ./...
go build -o bin/envdrift ./cmd/envdrift
```

- Static gate (format, vet, compile, tests): `make check` / `scripts/check.ps1`
- End-to-end gate (builds the binary, exercises it): `make verify` / `scripts/verify.ps1`

## Contributing

See [AGENTS.md](AGENTS.md) for conventions: build/test commands, architectural invariants, testing rules, and the PR workflow (feature branches → PRs to `main`).

## Security

EnvDrift runs hermetically: no network, no telemetry, no host-environment inheritance, no shell execution. Reports are redacted by default — states and value lengths only, never raw values. Never attach real dotenv files or secrets to bug reports. Details: [docs/security.md](docs/security.md).

## License

MIT — see [LICENSE](LICENSE).