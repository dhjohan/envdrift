package input

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadValidFile(t *testing.T) {
	p := writeTemp(t, "a.env", []byte("FOO=bar\n"))
	src, err := Load(p, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if src.Encoding != "utf-8" || src.LineEnding != "lf" {
		t.Fatalf("got %s/%s", src.Encoding, src.LineEnding)
	}
	if len(src.Digest) != 64 {
		t.Fatalf("digest = %q", src.Digest)
	}
}

func TestLoadBOMAndCRLF(t *testing.T) {
	p := writeTemp(t, "b.env", []byte("\xef\xbb\xbfA=1\r\nB=2\r\n"))
	src, err := Load(p, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if src.Encoding != "utf-8-bom" || src.LineEnding != "crlf" {
		t.Fatalf("got %s/%s", src.Encoding, src.LineEnding)
	}
}

func TestLoadCRAndMixed(t *testing.T) {
	p := writeTemp(t, "c.env", []byte("A=1\rB=2"))
	src, err := Load(p, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if src.LineEnding != "cr" {
		t.Fatalf("got %s", src.LineEnding)
	}
	p2 := writeTemp(t, "m.env", []byte("A=1\r\nB=2\n"))
	src2, err := Load(p2, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if src2.LineEnding != "mixed" {
		t.Fatalf("got %s", src2.LineEnding)
	}
}

func TestLoadRejectsInvalidUTF8AsIncomplete(t *testing.T) {
	p := writeTemp(t, "bad.env", []byte("A=\xff\n"))
	_, err := Load(p, nil, 0)
	if err == nil || !IsIncomplete(err) {
		t.Fatalf("err = %v, want incomplete", err)
	}
}

func TestLoadRejectsOversizeAsIncomplete(t *testing.T) {
	p := writeTemp(t, "big.env", []byte(strings.Repeat("x", 100)))
	_, err := Load(p, nil, 10)
	if err == nil || !IsIncomplete(err) {
		t.Fatalf("err = %v, want incomplete", err)
	}
	if _, err := Load(p, nil, 100); err != nil {
		t.Fatalf("limit equal to size should pass: %v", err)
	}
}

func TestLoadMaxBytesMaxInt64(t *testing.T) {
	p := writeTemp(t, "small.env", []byte("A=1\n"))
	src, err := Load(p, nil, math.MaxInt64)
	if err != nil {
		t.Fatalf("file at MaxInt64 limit: %v", err)
	}
	if string(src.Data) != "A=1\n" || src.SizeBytes != 4 {
		t.Fatalf("data = %q size = %d", src.Data, src.SizeBytes)
	}
	stdinSrc, err := Load("-", strings.NewReader("B=2\n"), math.MaxInt64)
	if err != nil {
		t.Fatalf("stdin at MaxInt64 limit: %v", err)
	}
	if string(stdinSrc.Data) != "B=2\n" || stdinSrc.SizeBytes != 4 {
		t.Fatalf("stdin data = %q size = %d", stdinSrc.Data, stdinSrc.SizeBytes)
	}
}

func TestLoadOversizeReportsTrueFileSize(t *testing.T) {
	p := writeTemp(t, "big.env", []byte(strings.Repeat("x", 103)))
	src, err := Load(p, nil, 10)
	if err == nil || !IsIncomplete(err) {
		t.Fatalf("err = %v, want incomplete", err)
	}
	if src.SizeBytes != 103 {
		t.Fatalf("SizeBytes = %d, want true file size 103", src.SizeBytes)
	}
	if len(src.Data) != 11 {
		t.Fatalf("read %d bytes, want max-bytes+1 = 11", len(src.Data))
	}
	if src.Digest != "" {
		t.Fatalf("digest = %q, want empty for incomplete oversized input", src.Digest)
	}
}

func TestLoadOversizeStdinReportsBytesExamined(t *testing.T) {
	src, err := Load("-", strings.NewReader(strings.Repeat("y", 100)), 10)
	if err == nil || !IsIncomplete(err) {
		t.Fatalf("err = %v, want incomplete", err)
	}
	if src.SizeBytes != 11 {
		t.Fatalf("SizeBytes = %d, want bytes examined (max-bytes+1 = 11)", src.SizeBytes)
	}
}

func TestLoadRejectsDirectory(t *testing.T) {
	_, err := Load(t.TempDir(), nil, 0)
	if err == nil || IsIncomplete(err) {
		t.Fatalf("err = %v, want IO error", err)
	}
}

func TestLoadStdin(t *testing.T) {
	src, err := Load("-", strings.NewReader("A=1\n"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if string(src.Data) != "A=1\n" {
		t.Fatalf("data = %q", src.Data)
	}
}

func TestLoadBaseEnvValid(t *testing.T) {
	p := writeTemp(t, "base.json", []byte(`{"HOST":"localhost","EMPTY":""}`))
	env, err := LoadBaseEnv(p)
	if err != nil {
		t.Fatal(err)
	}
	if env["HOST"] != "localhost" || env["EMPTY"] != "" {
		t.Fatalf("env = %v", env)
	}
}

func TestLoadBaseEnvEmptyPath(t *testing.T) {
	env, err := LoadBaseEnv("")
	if err != nil || len(env) != 0 {
		t.Fatalf("env = %v, err = %v", env, err)
	}
}

func TestLoadBaseEnvRejections(t *testing.T) {
	cases := map[string]string{
		"null.json":     `{"A":null}`,
		"number.json":   `{"A":1}`,
		"emptykey.json": `{"":"x"}`,
		"eqkey.json":    `{"A=B":"x"}`,
		"nulval.json":   `{"A":"x\u0000y"}`,
		"array.json":    `["A"]`,
		"toplevel.json": `null`,
	}
	for name, content := range cases {
		p := writeTemp(t, name, []byte(content))
		if _, err := LoadBaseEnv(p); err == nil {
			t.Errorf("%s: expected rejection", name)
		} else if IsIncomplete(err) {
			t.Errorf("%s: must be a config error, not incomplete", name)
		}
	}
}

func TestLoadBaseEnvRejectsOversize(t *testing.T) {
	big := `{"A":"` + strings.Repeat("x", int(MaxBaseEnvBytes)+16) + `"}`
	p := writeTemp(t, "big.json", []byte(big))
	if _, err := LoadBaseEnv(p); err == nil {
		t.Fatalf("expected oversize base env to be rejected")
	} else if IsIncomplete(err) {
		t.Fatalf("oversize base env must be a config error, not incomplete: %v", err)
	}
}
