#!/bin/sh
# EnvDrift end-to-end verification gate (POSIX).
# Builds the real envdrift binary and runs it against representative inputs,
# asserting exit codes and output. CHECK_COMMAND (make check / scripts/check.ps1)
# is necessary but not sufficient; VERIFY_COMMAND proves the shipped CLI actually
# works end to end with concrete, observable proof. Covers the exit-code
# precedence ladder (2->3->1->4->0), all four reader profiles, redaction, and
# atomic --out writing, and surfaces panic/crash traces as failures.
# Each probe corresponds to a row in docs/feature-map.md.
# Notes: deliberately no `set -e`; probes intentionally drive non-zero exit codes,
# which we capture via $? and compare. Only the build step fails hard.
cd "$(git rev-parse --show-toplevel)" || exit 1

BIN=bin/envdrift
echo "verify: building $BIN"
if ! go build -o "$BIN" ./cmd/envdrift; then
  echo "verify FAIL: go build"
  exit 1
fi

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
printf 'A=1\n' > "$WORK/clean.env"
printf 'A=${VAR:-default}\n' > "$WORK/drift.env"
printf '{"VAR":"base-var"}' > "$WORK/base.json"
printf 'A=\377\n' > "$WORK/bad.env"
printf 'A B=1\n' > "$WORK/rej.env"
printf 'export A=1\n' > "$WORK/mixed.env"
printf 'SECRET=${VAR:-s3cr3t-TOK}\n' > "$WORK/sec.env"
printf '{"VAR":"baseval"}' > "$WORK/secbase.json"

RW=fixtures/realworld
fail=0
probe() {
  name="$1"; want="$2"; expect="$3"; forbid="$4"; shift 4
  out=$("$BIN" "$@" 2>&1)
  code=$?
  ok=1
  crashed=0
  [ "$code" = "$want" ] || ok=0
  if [ -n "$expect" ]; then printf '%s' "$out" | grep -q "$expect" || ok=0; fi
  if [ -n "$forbid" ]; then printf '%s' "$out" | grep -q "$forbid" && ok=0; fi
  if printf '%s' "$out" | grep -Eq 'panic:|goroutine [0-9]+ \['; then ok=0; crashed=1; fi
  if [ "$ok" = 1 ]; then
    echo "verify PASS: $name (exit $code)"
  else
    echo "verify FAIL: $name (exit $code, want $want)"
    [ -n "$expect" ] && echo "  expected: $expect"
    [ -n "$forbid" ] && echo "  forbidden: $forbid"
    [ "$crashed" = 1 ] && echo "  UNEXPECTED panic/crash trace in output"
    echo "$out"
    fail=1
  fi
}

probe "version prints its version"       0 "envdrift version" "" version
probe "profiles lists all four"          0 "python-dotenv"    "" profiles
probe "clean comparison exits 0"         0 "" "" check "$WORK/clean.env" --profiles docker-cli,compose
probe "value drift exits 1"              1 "ENV_VALUE_DRIFT"  "" check "$WORK/drift.env" --base-env "$WORK/base.json" --profiles docker-cli,compose
probe "incomplete analysis exits 3"      3 "ENV_ANALYSIS_INCOMPLETE" "" check "$WORK/bad.env" --format json
probe "config error exits 2"             2 "" "" check "$WORK/clean.env" --profiles docker-cli --max-bytes 0
probe "universal rejection exits 4"      4 "" "" check "$WORK/rej.env" --profiles docker-cli,compose
probe "universal rejection text shows diagnostics" 4 "diagnostics:" "" check "$WORK/rej.env" --profiles docker-cli,compose
probe "all four profiles compare clean"  0 "" "" check "$WORK/clean.env" --profiles docker-cli,compose,node-dotenv,python-dotenv
probe "redaction hides secret by default" 1 "string(len=" "s3cr3t-TOK" check "$WORK/sec.env" --base-env "$WORK/secbase.json" --profiles docker-cli,compose
probe "show-values reveals secret"       1 "s3cr3t-TOK" "" check "$WORK/sec.env" --base-env "$WORK/secbase.json" --profiles docker-cli,compose --show-values
probe "help prints usage"                0 "Usage:" "" help
probe "fail-on never exits 0 on drift"   0 "ENV_VALUE_DRIFT" "" check "$WORK/drift.env" --base-env "$WORK/base.json" --profiles docker-cli,compose --fail-on never
probe "only-key filters findings"        0 "0 findings" "" check "$WORK/drift.env" --base-env "$WORK/base.json" --profiles docker-cli,compose --only-key ZZZ
probe "ignore suppresses a finding"      0 "(ignored)" "" check "$WORK/drift.env" --base-env "$WORK/base.json" --profiles docker-cli,compose --ignore ENV_VALUE_DRIFT:A
probe "ignore suppresses file-level finding with empty key" 0 "ENV_PARSE_ACCEPTANCE_DRIFT (ignored)" "" check "$WORK/mixed.env" --profiles docker-cli,compose --ignore ENV_PARSE_ACCEPTANCE_DRIFT:
probe "ignore rejects a non-empty key for a file-level rule" 2 "invalid --ignore" "" check "$WORK/mixed.env" --profiles docker-cli,compose --ignore ENV_PARSE_ACCEPTANCE_DRIFT:FOO
probe "out dash writes report to stdout"  0 '"schemaVersion":1' "" check "$WORK/clean.env" --profiles docker-cli,compose --format json --out -

probe "realworld compose scenario surfaces acceptance drift" 1 "ENV_PARSE_ACCEPTANCE_DRIFT" "r3al-l00king-synth3tic" check "$RW/01-compose-export.env" --base-env "$RW/base-env.json"
probe "realworld ci scenario surfaces interpolation drift"   1 "ENV_VALUE_DRIFT"            "db.internal"           check "$RW/02-ci-interpolation.env" --base-env "$RW/base-env.json"
probe "realworld node scenario surfaces presence drift"      1 "ENV_KEY_PRESENCE_DRIFT"     "p@ssw0rd-synth3tic"    check "$RW/03-node-app.env" --base-env "$RW/base-env.json"
probe "realworld multiline+unicode scenario"                 1 "ENV_VALUE_DRIFT"            "café"               check "$RW/04-multiline-unicode.env" --base-env "$RW/base-env.json"
probe "realworld payload scenario never executes"            0 "ENV_VALUE_DRIFT"            ""                      check "$RW/05-shell-payload.env" --fail-on never

rd1=$("$BIN" check "$RW/03-node-app.env" --base-env "$RW/base-env.json" --format json 2>/dev/null)
rd2=$("$BIN" check "$RW/03-node-app.env" --base-env "$RW/base-env.json" --format json 2>/dev/null)
if [ -n "$rd1" ] && [ "$rd1" = "$rd2" ]; then
  echo "verify PASS: realworld scenario output is byte-identical across runs"
else
  echo "verify FAIL: realworld determinism"
  fail=1
fi

OUTREPORT="$WORK/report.json"
oout=$("$BIN" check "$WORK/clean.env" --out "$OUTREPORT" --format json 2>&1)
ocode=$?
ook=1
[ "$ocode" = 0 ] || ook=0
[ -z "$oout" ] || ook=0
[ -f "$OUTREPORT" ] || ook=0
grep -q schemaVersion "$OUTREPORT" 2>/dev/null || ook=0
if [ "$ook" = 1 ]; then
  echo "verify PASS: out writes report file and keeps stdout empty (exit 0)"
else
  echo "verify FAIL: out write probe (exit $ocode; file exists: $([ -f "$OUTREPORT" ] && echo yes || echo no))"
  echo "$oout"
  fail=1
fi

jout=$("$BIN" check "$WORK/bad.env" --format json 2>&1)
jcode=$?
jok=1
[ "$jcode" = 3 ] || jok=0
jsp=""
for c in python python3; do
  if command -v "$c" >/dev/null 2>&1 && "$c" -c "pass" >/dev/null 2>&1; then jsp="$c"; break; fi
done
if [ -n "$jsp" ]; then
  printf '%s' "$jout" | "$jsp" -c "import sys,json; json.load(sys.stdin)" 2>/dev/null || jok=0
else
  echo "verify note: no python interpreter found; skipping JSON parse check"
fi
if [ "$jok" = 1 ]; then
  echo "verify PASS: json output is valid (exit 3, parses)"
else
  echo "verify FAIL: json validity (exit $jcode)"
  echo "$jout"
  fail=1
fi

sout=$(printf 'A=1\n' | "$BIN" check - --profiles docker-cli,compose 2>&1)
scode=$?
if [ "$scode" = 0 ] && printf '%s' "$sout" | grep -q '0 findings'; then
  echo "verify PASS: stdin input works (check -) (exit 0)"
else
  echo "verify FAIL: stdin input (exit $scode)"
  echo "$sout"
  fail=1
fi

spf=$("$BIN" check "$WORK/clean.env" --profiles docker-cli,compose --format sarif 2>&1)
spcode=$?
spok=1
[ "$spcode" = 0 ] || spok=0
printf '%s' "$spf" | grep -q '"name":"envdrift"' || spok=0
printf '%s' "$spf" | grep -q '"version":"2.1.0"' || spok=0
spparsed=1
if [ -n "$jsp" ]; then
  printf '%s' "$spf" | "$jsp" -c "import sys,json; json.load(sys.stdin)" 2>/dev/null || spparsed=0
fi
if [ "$spok" = 1 ] && [ "$spparsed" = 1 ]; then
  echo "verify PASS: sarif output is SARIF 2.1.0 (exit 0, parses)"
else
  echo "verify FAIL: sarif (exit $spcode, parses=$spparsed)"
  echo "$spf"
  fail=1
fi

pfout=$("$BIN" check "$WORK/clean.env" --profiles docker-cli,compose --format json --pretty 2>&1)
pfcode=$?
pfok=1
[ "$pfcode" = 0 ] || pfok=0
printf '%s' "$pfout" | grep -q '^  "' || pfok=0
pfparsed=1
if [ -n "$jsp" ]; then
  printf '%s' "$pfout" | "$jsp" -c "import sys,json; json.load(sys.stdin)" 2>/dev/null || pfparsed=0
fi
if [ "$pfok" = 1 ] && [ "$pfparsed" = 1 ]; then
  echo "verify PASS: pretty json is indented and parses (exit 0)"
else
  echo "verify FAIL: pretty json (exit $pfcode, parses=$pfparsed)"
  echo "$pfout"
  fail=1
fi

if [ "$fail" != 0 ]; then
  exit 1
fi
echo "verify: all end-to-end probes passed"