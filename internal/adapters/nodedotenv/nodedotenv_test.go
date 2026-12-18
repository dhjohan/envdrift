package nodedotenv

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dhjohan/EnvDrift/internal/core"
)

var _ core.Profile = New()

func runParse(t *testing.T, input string) map[string]core.Value {
	t.Helper()
	res := New().Run([]byte(input), nil)
	if !res.Accepted {
		t.Fatalf("node parse must always accept, got %+v", res)
	}
	return res.Values
}

func TestBasicAndDuplicates(t *testing.T) {
	v := runParse(t, "A=1\nA=2\nB=x\n")
	if v["A"].Value != "2" || v["B"].Value != "x" {
		t.Fatalf("values = %v", v)
	}
}

func TestBareKeyWithoutSeparatorIsIgnored(t *testing.T) {
	v := runParse(t, "BARE\n")
	if len(v) != 0 {
		t.Fatalf("values = %v, want empty", v)
	}
}

func TestEmptyValue(t *testing.T) {
	v := runParse(t, "KEY=\n")
	if v["KEY"].State != core.StateEmpty {
		t.Fatalf("KEY = %+v, want empty", v["KEY"])
	}
}

func TestColonSeparator(t *testing.T) {
	v := runParse(t, "KEY: value\n")
	if v["KEY"].Value != "value" {
		t.Fatalf("values = %v", v)
	}
	if got := runParse(t, "KEY:value\n"); len(got) != 0 {
		t.Fatalf("KEY:value must be ignored, got %v", got)
	}
	if got := runParse(t, "KEY : value\n"); len(got) != 0 {
		t.Fatalf("KEY : value must be ignored, got %v", got)
	}
}

func TestQuotedValuesAndEscapes(t *testing.T) {
	v := runParse(t, "A=\"say \\\"hi\\\"\"\nB='it\\'s'\nC=`tick`\n")
	if v["A"].Value != `say \"hi\"` {
		t.Fatalf("A = %q", v["A"].Value)
	}
	if v["B"].Value != `it\'s` {
		t.Fatalf("B = %q", v["B"].Value)
	}
	if v["C"].Value != "tick" {
		t.Fatalf("C = %q", v["C"].Value)
	}
}

func TestDoubleQuoteNewlineExpansion(t *testing.T) {
	v := runParse(t, "A=\"line1\\nline2\"\nB=line1\\nline2\n")
	if v["A"].Value != "line1\nline2" {
		t.Fatalf("A = %q", v["A"].Value)
	}
	if v["B"].Value != `line1\nline2` {
		t.Fatalf("B = %q (unquoted must not expand)", v["B"].Value)
	}
}

func TestMultilineDoubleQuoted(t *testing.T) {
	v := runParse(t, "KEY=\"line1\nline2\"\n")
	if v["KEY"].Value != "line1\nline2" {
		t.Fatalf("KEY = %q", v["KEY"].Value)
	}
}

func TestUnterminatedQuoteFallsBackToUnquoted(t *testing.T) {
	v := runParse(t, "KEY=\"unterminated\n")
	if v["KEY"].Value != "\"unterminated" {
		t.Fatalf("KEY = %q", v["KEY"].Value)
	}
}

func TestInlineComments(t *testing.T) {
	v := runParse(t, "A=value # comment\nB=val#ue\nC=\"a#b\"\n")
	if v["A"].Value != "value" || v["B"].Value != "val" || v["C"].Value != "a#b" {
		t.Fatalf("values = %v", v)
	}
}

func TestExportPrefix(t *testing.T) {
	v := runParse(t, "export KEY=value\n")
	if v["KEY"].Value != "value" {
		t.Fatalf("values = %v", v)
	}
}

func TestBOMIsWhitespace(t *testing.T) {
	v := runParse(t, "\ufeffKEY=value\n")
	if v["KEY"].Value != "value" {
		t.Fatalf("values = %v", v)
	}
}

func TestCRLFAndCR(t *testing.T) {
	v := runParse(t, "A=1\r\nB=2\rC=3")
	if v["A"].Value != "1" || v["B"].Value != "2" || v["C"].Value != "3" {
		t.Fatalf("values = %v", v)
	}
}

func TestUnquotedValueKeepsUnicodeLineSeparator(t *testing.T) {
	v := runParse(t, "KEY=value\u2028NEXT=1")
	if len(v) != 1 || v["KEY"].Value != "value\u2028NEXT=1" {
		t.Fatalf("values = %v", v)
	}
}

func TestUnicodeLineBoundaryEndsQuotedMatch(t *testing.T) {
	v := runParse(t, "A=\"abc\"\u2028\"def\"")
	if v["A"].Value != "abc" {
		t.Fatalf("A = %q", v["A"].Value)
	}
	v2 := runParse(t, "A=\"abc\"\u2028\"def\"\nB=1\n")
	if v2["A"].Value != "abc" || v2["B"].Value != "1" {
		t.Fatalf("values = %v", v2)
	}
}

func TestExportUsedAsKey(t *testing.T) {
	v := runParse(t, "export = 1\n")
	if v["export"].Value != "1" {
		t.Fatalf("export must be usable as a key, got %v", v)
	}
	v2 := runParse(t, "export KEY=value\n")
	if v2["KEY"].Value != "value" {
		t.Fatalf("export prefix must still work, got %v", v2)
	}
	v3 := runParse(t, "export export=1\n")
	if v3["export"].Value != "1" {
		t.Fatalf("export export=1 must yield export=1, got %v", v3)
	}
}

func TestNoInterpolation(t *testing.T) {
	v := runParse(t, "A=$VAR\nB=${VAR:-default}\n")
	if v["A"].Value != "$VAR" || v["B"].Value != "${VAR:-default}" {
		t.Fatalf("values = %v", v)
	}
}

func TestInvalidLinesSkipped(t *testing.T) {
	v := runParse(t, "=value\nKEY NAME=x\n\"KEY\"=y\nKE\tY=z\n")
	if len(v) != 0 {
		t.Fatalf("values = %v, want empty", v)
	}
}

func TestInvalidUTF8BecomesReplacement(t *testing.T) {
	res := New().Run([]byte("KEY=va\xfflue\n"), nil)
	if res.Values["KEY"].Value != "va�lue" {
		t.Fatalf("KEY = %q", res.Values["KEY"].Value)
	}
}

func TestConsecutiveInvalidBytesEachBecomeReplacement(t *testing.T) {
	res := New().Run([]byte("KEY=va\xff\xfflue\n"), nil)
	if res.Values["KEY"].Value != "va��lue" {
		t.Fatalf("KEY = %q, want two U+FFFD", res.Values["KEY"].Value)
	}
}

func TestTruncatedUTF8SequenceIsOneReplacement(t *testing.T) {
	res := New().Run([]byte("KEY=va\xe4\xb8lue\n"), nil)
	if res.Values["KEY"].Value != "va�lue" {
		t.Fatalf("KEY = %q, want one U+FFFD", res.Values["KEY"].Value)
	}
}

func TestProtoIsNotAnOwnKey(t *testing.T) {
	v := runParse(t, "__proto__=x\nA=1\nconstructor=y\n")
	if len(v) != 2 {
		t.Fatalf("values = %v, want only A and constructor", v)
	}
	if v["A"].Value != "1" || v["constructor"].Value != "y" {
		t.Fatalf("values = %v", v)
	}
	if _, ok := v["__proto__"]; ok {
		t.Fatalf("__proto__ must not be an enumerable own key")
	}
}

func TestQuotedBacktrackingMatchesUpstream(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  map[string]core.Value
	}{
		{
			name:  "escaped quote at EOF closes after backtracking",
			input: "A=\"\\\\\"\n",
			want:  map[string]core.Value{"A": {State: core.StateString, Value: "\\\\"}},
		},
		{
			name:  "backslash-r expands after backtracked close",
			input: "A=\"\\r\\\\\"\n",
			want:  map[string]core.Value{"A": {State: core.StateString, Value: "\r\\\\"}},
		},
		{
			name:  "carriage return normalizes before backtracked close",
			input: "A=\"\r\\\\\"\n",
			want:  map[string]core.Value{"A": {State: core.StateString, Value: "\n\\\\"}},
		},
		{
			name:  "unicode separator after backtracked close",
			input: "D=\"\\\\\"\u2028b",
			want:  map[string]core.Value{"D": {State: core.StateString, Value: "\\\\"}},
		},
		{
			name:  "single quote backtracked close",
			input: "A='x\\\\'\n",
			want:  map[string]core.Value{"A": {State: core.StateString, Value: "x\\\\"}},
		},
		{
			name:  "backtick backtracked close",
			input: "A=`x\\\\`\n",
			want:  map[string]core.Value{"A": {State: core.StateString, Value: "x\\\\"}},
		},
		{
			name:  "escaped quote closes when trailing check backtracks",
			input: "A=\"a\\\" # c\" d\n",
			want:  map[string]core.Value{"A": {State: core.StateString, Value: "a\\"}},
		},
		{
			name:  "unicode paragraph separator after single quote close",
			input: "A='a\\'b' \u2029c\n",
			want:  map[string]core.Value{"A": {State: core.StateString, Value: "a\\'b"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := runParse(t, tc.input)
			if len(got) != len(tc.want) {
				t.Fatalf("keys = %v, want %v", got, tc.want)
			}
			for k, want := range tc.want {
				if got[k] != want {
					t.Fatalf("%s = %+v, want %+v", k, got[k], want)
				}
			}
		})
	}
}

type seededRecord struct {
	Name     string                 `json:"name"`
	Content  string                 `json:"content_b64"`
	Accepted bool                   `json:"accepted"`
	Values   map[string]seededValue `json:"values"`
}

type seededValue struct {
	State string  `json:"state"`
	Value *string `json:"value"`
}

func runSeededDifferential(t *testing.T, path string, wantRecords int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seeded corpus: %v", err)
	}
	records := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var rec seededRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("bad record: %v", err)
		}
		t.Run(rec.Name, func(t *testing.T) {
			raw, err := base64.StdEncoding.DecodeString(rec.Content)
			if err != nil {
				t.Fatal(err)
			}
			got := New().Run(raw, nil)
			if got.Accepted != rec.Accepted {
				t.Fatalf("accepted = %v, oracle %v", got.Accepted, rec.Accepted)
			}
			if len(got.Values) != len(rec.Values) {
				t.Fatalf("key count = %d, oracle %d; input %q; got %v oracle %v", len(got.Values), len(rec.Values), raw, got.Values, rec.Values)
			}
			for k, ov := range rec.Values {
				gv, ok := got.Values[k]
				if !ok {
					t.Errorf("key %q missing; input %q", k, raw)
					continue
				}
				if string(gv.State) != ov.State {
					t.Errorf("key %q state = %q, oracle %q; input %q", k, gv.State, ov.State, raw)
				}
				want := ""
				if ov.Value != nil {
					want = *ov.Value
				}
				if gv.State != "null" && gv.Value != want {
					t.Errorf("key %q value = %q, oracle %q; input %q", k, gv.Value, want, raw)
				}
			}
		})
		records++
	}
	if records != wantRecords {
		t.Fatalf("records = %d, want %d", records, wantRecords)
	}
}

func TestSeededDifferentialAgainstNodeOracle(t *testing.T) {
	path := filepath.Join("..", "..", "..", "fixtures", "differential", "node-seeded.jsonl")
	runSeededDifferential(t, path, 200)
}

func TestQuoteBacktrackingDifferentialAgainstNodeOracle(t *testing.T) {
	path := filepath.Join("..", "..", "..", "fixtures", "differential", "node-quote.jsonl")
	runSeededDifferential(t, path, 160)
}
