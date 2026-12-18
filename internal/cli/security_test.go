package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTerminalEscapeInjectionSanitized(t *testing.T) {
	p := tempFixture(t, "A\x1b[31m=${VAR:-x}\n")
	base := tempBaseEnv(t, `{"VAR":"base-var"}`)
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--base-env", base)
	if code != ExitDrift {
		t.Fatalf("exit = %d, want 1; out=%q", code, out)
	}
	if strings.Contains(out, "\x1b") {
		t.Fatalf("text output contains a raw ESC character: %q", out)
	}
	code2, jsonOut, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--base-env", base, "--format", "json")
	if code2 != ExitDrift {
		t.Fatalf("exit = %d", code2)
	}
	if strings.Contains(jsonOut, "\x1b") {
		t.Fatalf("JSON output contains a raw ESC character: %q", jsonOut)
	}
}

func TestShellPayloadIsNeverExecuted(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "payload.env")
	marker := filepath.Join(dir, "pwned")
	content := "A=$(touch " + marker + ")\nB=`touch " + marker + "`\n"
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, _ := run(t, "check", p, "--profiles", "docker-cli,compose,node-dotenv,python-dotenv")
	if code != ExitDrift && code != ExitOK {
		t.Fatalf("exit = %d, want drift or clean comparison", code)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("shell payload was executed: %s exists", marker)
	}
}

func TestSecretBearingParserErrorRedacted(t *testing.T) {
	p := tempFixture(t, "SECRET=\"s3cr3t-token\n")
	code, out, _ := run(t, "check", p, "--profiles", "compose", "--format", "json")
	if code != ExitAllRejected {
		t.Fatalf("exit = %d, want 4", code)
	}
	if strings.Contains(out, "s3cr3t-token") {
		t.Fatalf("diagnostic leaked a secret: %s", out)
	}
	if !strings.Contains(out, "<redacted>") {
		t.Fatalf("expected redacted diagnostic: %s", out)
	}
	codeText, outText, _ := run(t, "check", p, "--profiles", "compose")
	if codeText != ExitAllRejected {
		t.Fatalf("text exit = %d, want 4", codeText)
	}
	if strings.Contains(outText, "s3cr3t-token") {
		t.Fatalf("text diagnostic leaked a secret: %s", outText)
	}
	if !strings.Contains(outText, "<redacted>") {
		t.Fatalf("expected redacted text diagnostic: %s", outText)
	}
}

func TestHTMLInjectionNotEmittedByDefault(t *testing.T) {
	p := tempFixture(t, "A=${VAR:-default}\n")
	base := tempBaseEnv(t, `{"VAR":"<script>alert(1)</script>"}`)
	code, out, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--base-env", base, "--format", "json")
	if code != ExitDrift {
		t.Fatalf("exit = %d", code)
	}
	if strings.Contains(out, "<script>") {
		t.Fatalf("default output contains a raw HTML payload: %s", out)
	}
	code2, out2, _ := run(t, "check", p, "--profiles", "docker-cli,compose", "--base-env", base, "--format", "json", "--show-values")
	if code2 != ExitDrift {
		t.Fatalf("exit = %d", code2)
	}
	if !strings.Contains(out2, "<script>") {
		t.Fatalf("--show-values should include the escaped value: %s", out2)
	}
}
