package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = Run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func tempFixture(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fixture.env")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func tempBaseEnv(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "base.json")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestVersion(t *testing.T) {
	code, out, _ := run(t, "version")
	if code != ExitOK {
		t.Fatalf("exit = %d, want %d", code, ExitOK)
	}
	if !strings.Contains(out, "envdrift version") {
		t.Fatalf("stdout = %q, want a version line", out)
	}
}

func TestProfilesListsAllFourPinned(t *testing.T) {
	code, out, _ := run(t, "profiles")
	if code != ExitOK {
		t.Fatalf("exit = %d, want %d", code, ExitOK)
	}
	for _, id := range []string{"docker-cli", "compose", "node-dotenv", "python-dotenv"} {
		if !strings.Contains(out, id) {
			t.Errorf("profiles output missing %q:\n%s", id, out)
		}
	}
	for _, rel := range []string{"v29.10.1", "v2.17.0", "v18.0.10", "v1.2.4"} {
		if !strings.Contains(out, rel) {
			t.Errorf("profiles output missing release %q:\n%s", rel, out)
		}
	}
}

func TestCheckUsageError(t *testing.T) {
	code, _, _ := run(t, "check")
	if code != ExitError {
		t.Fatalf("exit = %d, want %d", code, ExitError)
	}
}

func TestCheckMissingFileIsIOError(t *testing.T) {
	code, _, _ := run(t, "check", filepath.Join(t.TempDir(), "missing.env"), "--profiles", "docker-cli,compose")
	if code != ExitError {
		t.Fatalf("exit = %d, want %d", code, ExitError)
	}
}

func TestCheckDefaultProfilesComplete(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	code, out, _ := run(t, "check", p)
	if code != ExitOK {
		t.Fatalf("exit = %d, want %d (all four profiles implemented); out=%s", code, ExitOK, out)
	}
	if strings.Contains(out, "ENV_ANALYSIS_INCOMPLETE") {
		t.Fatalf("default profiles must be complete: %s", out)
	}
}

func TestCheckVerticalSliceClean(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose")
	if code != ExitOK {
		t.Fatalf("exit = %d, want %d; out=%s", code, ExitOK, out)
	}
}

func TestCheckValueDrift(t *testing.T) {
	p := tempFixture(t, "A=${VAR:-default}\n")
	base := tempBaseEnv(t, `{"VAR":"base-var"}`)
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--base-env", base)
	if code != ExitDrift {
		t.Fatalf("exit = %d, want %d; out=%s", code, ExitDrift, out)
	}
	if !strings.Contains(out, "ENV_VALUE_DRIFT") {
		t.Fatalf("stdout = %q, want value drift", out)
	}
}

func TestCheckFailOnNever(t *testing.T) {
	p := tempFixture(t, "A=${VAR:-default}\n")
	base := tempBaseEnv(t, `{"VAR":"base-var"}`)
	code, _, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--base-env", base, "--fail-on", "never")
	if code != ExitOK {
		t.Fatalf("exit = %d, want %d", code, ExitOK)
	}
}

func TestCheckUniversalRejection(t *testing.T) {
	p := tempFixture(t, "A B=1\n")
	code, _, _ := run(t, "check", p, "--profiles", "docker-cli,compose")
	if code != ExitAllRejected {
		t.Fatalf("exit = %d, want %d", code, ExitAllRejected)
	}
}

func TestCheckUniversalRejectionTextShowsDiagnostics(t *testing.T) {
	p := tempFixture(t, "A B=1\n")
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose")
	if code != ExitAllRejected {
		t.Fatalf("exit = %d, want %d", code, ExitAllRejected)
	}
	if !strings.Contains(out, "diagnostics:\n  compose: ") || !strings.Contains(out, "\n  docker-cli: ") {
		t.Fatalf("universal rejection text missing per-profile diagnostics: %q", out)
	}
	if !strings.HasSuffix(out, "0 findings (0 ignored), exit 4\n") {
		t.Fatalf("universal rejection text summary unexpected: %q", out)
	}
}

func TestCheckIncompleteTextShowsDiagnostics(t *testing.T) {
	p := tempFixture(t, "A=\xff\n")
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose")
	if code != ExitIncomplete {
		t.Fatalf("exit = %d, want %d", code, ExitIncomplete)
	}
	if !strings.Contains(out, "diagnostics:\n  compose: analysis not performed: ") ||
		!strings.Contains(out, "\n  docker-cli: analysis not performed: ") {
		t.Fatalf("incomplete text missing per-profile diagnostics: %q", out)
	}
	if !strings.Contains(out, "1 findings (0 ignored), exit 3\n") {
		t.Fatalf("incomplete text summary unexpected: %q", out)
	}
}

func TestNodeProfileEndToEnd(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	code, out, _ := run(t, "check", p, "--profiles", "node-dotenv")
	if code != ExitOK {
		t.Fatalf("exit = %d, want 0; out=%s", code, out)
	}
	if strings.Contains(out, "ENV_ANALYSIS_INCOMPLETE") {
		t.Fatalf("node-dotenv must be fully served by the CLI: %s", out)
	}
}

func TestPythonProfileEndToEnd(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	code, out, _ := run(t, "check", p, "--profiles", "python-dotenv")
	if code != ExitOK {
		t.Fatalf("exit = %d, want 0; out=%s", code, out)
	}
	if strings.Contains(out, "ENV_ANALYSIS_INCOMPLETE") {
		t.Fatalf("python-dotenv must be fully served by the CLI: %s", out)
	}
}

func TestCheckUnknownProfile(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	code, _, _ := run(t, "check", p, "--profiles", "bogus")
	if code != ExitError {
		t.Fatalf("exit = %d, want %d", code, ExitError)
	}
}

func TestCheckJSONDeterministic(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	_, out1, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--format", "json")
	_, out2, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--format", "json")
	if out1 != out2 {
		t.Fatalf("JSON output not byte-identical across runs")
	}
	var parsed struct {
		SchemaVersion int `json:"schemaVersion"`
	}
	if err := json.Unmarshal([]byte(out1), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out1)
	}
	if parsed.SchemaVersion != 1 {
		t.Fatalf("schemaVersion = %d", parsed.SchemaVersion)
	}
}

func TestCheckSARIFOutput(t *testing.T) {
	p := tempFixture(t, "A=${VAR:-default}\n")
	base := tempBaseEnv(t, `{"VAR":"base-var"}`)
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--base-env", base, "--format", "sarif")
	if code != ExitDrift {
		t.Fatalf("exit = %d, want 1", code)
	}
	var log struct {
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Rules []struct {
						ID string `json:"id"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID string `json:"ruleId"`
			} `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal([]byte(out), &log); err != nil {
		t.Fatalf("invalid SARIF: %v\n%s", err, out)
	}
	if log.Version != "2.1.0" || len(log.Runs[0].Tool.Driver.Rules) != 5 {
		t.Fatalf("SARIF structure unexpected: %s", out)
	}
	if log.Runs[0].Results[0].RuleID != "ENV_VALUE_DRIFT" {
		t.Fatalf("result rule = %q", log.Runs[0].Results[0].RuleID)
	}
}

func TestCheckOutLeavesStdoutEmpty(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	out := filepath.Join(t.TempDir(), "report.json")
	code, stdout, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--format", "json", "--out", out)
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty with --out", stdout)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"schemaVersion":1`) {
		t.Fatalf("report file = %s", data)
	}
}

func TestCheckOutDashWritesStdout(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	code, stdout, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--format", "json", "--out", "-")
	if code != ExitOK {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(stdout, `"schemaVersion":1`) {
		t.Fatalf("stdout = %q, want JSON report", stdout)
	}
}

func TestOversizedReportUsesTrueFileSize(t *testing.T) {
	p := tempFixture(t, strings.Repeat("x", 25)+"\n")
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--max-bytes", "10", "--format", "json")
	if code != ExitIncomplete {
		t.Fatalf("exit = %d, want %d; out=%s", code, ExitIncomplete, out)
	}
	var parsed struct {
		Input struct {
			SizeBytes    int64  `json:"sizeBytes"`
			DigestSHA256 string `json:"digestSha256"`
		} `json:"input"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if parsed.Input.SizeBytes != 26 {
		t.Fatalf("sizeBytes = %d, want true file size 26", parsed.Input.SizeBytes)
	}
	if parsed.Input.DigestSHA256 != "" {
		t.Fatalf("digestSha256 = %q, want empty for incomplete oversized input", parsed.Input.DigestSHA256)
	}
}

func TestCheckMaxBytesMaxInt64ReadsInput(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--max-bytes", "9223372036854775807", "--format", "json")
	if code != ExitOK {
		t.Fatalf("exit = %d, want %d; out=%s", code, ExitOK, out)
	}
	if !strings.Contains(out, `"sizeBytes":4`) {
		t.Fatalf("report did not record full 4-byte input at MaxInt64: %s", out)
	}
}

func TestIncompletePrecedenceOverDrift(t *testing.T) {
	p := tempFixture(t, "A=\xff\n")
	code, out, _ := run(t, "check", p, "--format", "json")
	if code != ExitIncomplete {
		t.Fatalf("exit = %d, want 3 (incomplete takes precedence); out=%s", code, out)
	}
	if !strings.Contains(out, "ENV_ANALYSIS_INCOMPLETE") {
		t.Fatalf("expected incomplete finding: %s", out)
	}
}

func TestUnionOfKeysPresenceDrift(t *testing.T) {
	p := tempFixture(t, "KEY =nbsp\n")
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--format", "json")
	if code != ExitDrift {
		t.Fatalf("exit = %d, want 1; out=%s", code, out)
	}
	if strings.Count(out, `"ruleId":"ENV_KEY_PRESENCE_DRIFT"`) != 2 {
		t.Fatalf("expected two presence-drift findings from the key union, got: %s", out)
	}
}

func TestIgnoreSuppressesDrift(t *testing.T) {
	p := tempFixture(t, "A=${VAR:-default}\n")
	base := tempBaseEnv(t, `{"VAR":"base-var"}`)
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--base-env", base, "--ignore", "ENV_VALUE_DRIFT:A")
	if code != ExitOK {
		t.Fatalf("exit = %d, want 0 when the only finding is ignored; out=%s", code, out)
	}
	if !strings.Contains(out, "(ignored)") {
		t.Fatalf("expected an ignored finding in output: %s", out)
	}
}

func TestOnlyKeyFiltersFindings(t *testing.T) {
	p := tempFixture(t, "A=${VAR:-default}\nB=${VAR:-other}\n")
	base := tempBaseEnv(t, `{"VAR":"base-var"}`)
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--base-env", base, "--only-key", "A")
	if code != ExitDrift {
		t.Fatalf("exit = %d", code)
	}
	if strings.Contains(out, "ENV_VALUE_DRIFT B") {
		t.Fatalf("--only-key A must filter out B: %s", out)
	}
	if !strings.Contains(out, "ENV_VALUE_DRIFT A") {
		t.Fatalf("--only-key A must keep A: %s", out)
	}
}

func TestInvalidIgnoreRejected(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	cases := []string{
		"bogus",
		"ENV_VALUE_DRIFT:",
		"ENV_PARSE_ACCEPTANCE_DRIFT:FOO",
		"ENV_ANALYSIS_INCOMPLETE:FOO",
	}
	for _, entry := range cases {
		code, _, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--ignore", entry)
		if code != ExitError {
			t.Fatalf("--ignore %q: exit = %d, want 2", entry, code)
		}
	}
}

func TestIgnoreFileLevelFindingWithEmptyKey(t *testing.T) {
	p := tempFixture(t, "export A=1\n")
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--ignore", "ENV_PARSE_ACCEPTANCE_DRIFT:")
	if code != ExitOK {
		t.Fatalf("exit = %d, want 0; out=%s", code, out)
	}
	if !strings.Contains(out, "ENV_PARSE_ACCEPTANCE_DRIFT (ignored)") {
		t.Fatalf("file-level finding was not ignored: %s", out)
	}
}

func TestShortCommitHandlesShortValue(t *testing.T) {
	if got := shortCommit("abc"); got != "abc" {
		t.Fatalf("shortCommit(abc) = %q", got)
	}
	if got := shortCommit("0123456789abcdef"); got != "0123456789ab" {
		t.Fatalf("shortCommit(long) = %q", got)
	}
}

func TestIncompleteInputEmitsMachineReadableReport(t *testing.T) {
	p := tempFixture(t, "A=\xff\n")
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--format", "json")
	if code != ExitIncomplete {
		t.Fatalf("exit = %d, want 3", code)
	}
	var parsed struct {
		SchemaVersion int `json:"schemaVersion"`
		Input         struct {
			Encoding string `json:"encoding"`
		} `json:"input"`
		Profiles []struct {
			ID string `json:"id"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if !strings.Contains(out, "ENV_ANALYSIS_INCOMPLETE") {
		t.Fatalf("expected incomplete finding: %s", out)
	}
	if parsed.Input.Encoding != "unknown" {
		t.Fatalf("encoding = %q, want unknown", parsed.Input.Encoding)
	}
	if len(parsed.Profiles) != 2 {
		t.Fatalf("profiles = %d, want 2 (schema minItems 1)", len(parsed.Profiles))
	}
}

func TestComposeDiagnosticRedacted(t *testing.T) {
	p := tempFixture(t, "KEY=\"unterminated\n")
	code, out, _ := run(t, "check", p, "--profiles", "compose", "--format", "json")
	if code != ExitAllRejected {
		t.Fatalf("exit = %d, want 4 (single profile rejected)", code)
	}
	if strings.Contains(out, "\"unterminated") {
		t.Fatalf("diagnostic leaked raw value: %s", out)
	}
	if !strings.Contains(out, "<redacted>") {
		t.Fatalf("expected redacted diagnostic: %s", out)
	}
}

func TestTextSanitizesControlCharsInKeys(t *testing.T) {
	p := tempFixture(t, "A\rB=${VAR:-x}\n")
	base := tempBaseEnv(t, `{"VAR":"base-var"}`)
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--base-env", base)
	if code != ExitDrift {
		t.Fatalf("exit = %d, want 1; out=%q", code, out)
	}
	if strings.Contains(out, "\r") {
		t.Fatalf("text output contains a raw carriage return: %q", out)
	}
	if !strings.Contains(out, `\x0d`) {
		t.Fatalf("expected escaped carriage return in key: %q", out)
	}
}

func TestUnknownCommand(t *testing.T) {
	code, _, stderr := run(t, "frobnicate")
	if code != ExitError {
		t.Fatalf("exit = %d, want %d", code, ExitError)
	}
	if !strings.Contains(stderr, "unknown command") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestHelp(t *testing.T) {
	code, out, _ := run(t, "help")
	if code != ExitOK || !strings.Contains(out, "Usage:") {
		t.Fatalf("code = %d, out = %q", code, out)
	}
}

func TestNoArgs(t *testing.T) {
	code, _, stderr := run(t)
	if code != ExitError || !strings.Contains(stderr, "Usage:") {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
}

func TestCheckMaxBytesRejectsNonPositive(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	if code, _, _ := run(t, "check", p, "--profiles", "docker-cli", "--max-bytes", "0"); code != ExitError {
		t.Fatalf("zero --max-bytes: exit = %d, want %d", code, ExitError)
	}
	if code, _, _ := run(t, "check", p, "--profiles", "docker-cli", "--max-bytes", "-5"); code != ExitError {
		t.Fatalf("negative --max-bytes: exit = %d, want %d", code, ExitError)
	}
}

func TestCheckDuplicateProfilesDeduped(t *testing.T) {
	p := tempFixture(t, "A=1\n")
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose,docker-cli", "--format", "json")
	if code != ExitOK {
		t.Fatalf("exit = %d, want %d; out=%s", code, ExitOK, out)
	}
	var parsed struct {
		Profiles []struct {
			ID string `json:"id"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if len(parsed.Profiles) != 2 {
		t.Fatalf("profiles = %d, want 2 (duplicates collapsed): %s", len(parsed.Profiles), out)
	}
	if parsed.Profiles[0].ID != "docker-cli" || parsed.Profiles[1].ID != "compose" {
		t.Fatalf("profile order = %q,%q, want docker-cli,compose", parsed.Profiles[0].ID, parsed.Profiles[1].ID)
	}
}
