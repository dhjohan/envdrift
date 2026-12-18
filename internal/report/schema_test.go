package report

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dhjohan/EnvDrift/internal/core"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestJSONOutputValidatesAgainstSchemaV1(t *testing.T) {
	schemaPath := filepath.Join("..", "..", "schemas", "report.schema.json")
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	var schemaDoc any
	if err := json.Unmarshal(data, &schemaDoc); err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	if err := compiler.AddResource("report.schema.json", schemaDoc); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile("report.schema.json")
	if err != nil {
		t.Fatalf("schema does not compile: %v", err)
	}

	cases := map[string]Report{
		"clean": sampleReport(false),
		"showValues": func() Report {
			r := sampleReport(true)
			return r
		}(),
		"incomplete": func() Report {
			r := sampleReport(false)
			r.Findings = []core.Finding{{
				RuleID:     core.RuleAnalysisIncomplete,
				Key:        "",
				PerProfile: map[string]core.ProfileKeyState{},
				Detail:     "input is not valid UTF-8",
			}}
			return r
		}(),
		"fileLevelIgnore": func() Report {
			r := sampleReport(false)
			r.Options.Ignore = []string{core.RuleParseAcceptanceDrift + ":"}
			return r
		}(),
	}
	for name, r := range cases {
		var out bytes.Buffer
		if err := JSON(&out, r, false); err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(doc); err != nil {
			t.Errorf("%s: report does not validate against schema v1: %v\n%s", name, err, out.String())
		}
	}
}

func TestSARIFDeterministicAndRedacted(t *testing.T) {
	r := sampleReport(false)
	var a, b bytes.Buffer
	if err := SARIF(&a, r, false); err != nil {
		t.Fatal(err)
	}
	if err := SARIF(&b, r, false); err != nil {
		t.Fatal(err)
	}
	if a.String() != b.String() {
		t.Fatal("SARIF output not deterministic")
	}
	if strings.Contains(a.String(), "s3cr3t") {
		t.Fatalf("SARIF leaked a value: %s", a.String())
	}
	var log struct {
		Version string `json:"version"`
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name  string `json:"name"`
					Rules []struct {
						ID string `json:"id"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID string `json:"ruleId"`
			} `json:"results"`
			Properties struct {
				ExitCode int `json:"exitCode"`
			} `json:"properties"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(a.Bytes(), &log); err != nil {
		t.Fatal(err)
	}
	if log.Version != "2.1.0" {
		t.Fatalf("version = %q", log.Version)
	}
	if len(log.Runs) != 1 {
		t.Fatalf("runs = %d", len(log.Runs))
	}
	if len(log.Runs[0].Tool.Driver.Rules) != 5 {
		t.Fatalf("rules = %d, want 5 stable rule definitions", len(log.Runs[0].Tool.Driver.Rules))
	}
	if log.Runs[0].Results[0].RuleID != "ENV_VALUE_DRIFT" {
		t.Fatalf("result rule = %q", log.Runs[0].Results[0].RuleID)
	}
	if log.Runs[0].Properties.ExitCode != 1 {
		t.Fatalf("exitCode = %d", log.Runs[0].Properties.ExitCode)
	}
}

func TestSARIFOmitsIgnoredFindings(t *testing.T) {
	r := sampleReport(false)
	r.Findings[0].Ignored = true
	var out bytes.Buffer
	if err := SARIF(&out, r, false); err != nil {
		t.Fatal(err)
	}
	var log struct {
		Runs []struct {
			Results []json.RawMessage `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(out.Bytes(), &log); err != nil {
		t.Fatal(err)
	}
	if len(log.Runs[0].Results) != 0 {
		t.Fatalf("ignored findings must not appear in SARIF results: %s", out.String())
	}
}

func TestSARIFArtifactURIs(t *testing.T) {
	cases := map[string]string{
		"-":                "",
		"":                 "",
		"fixture.env":      "fixture.env",
		"dir/a b#c?.env":   "dir/a%20b%23c%3F.env",
		"C:/envs/a b.env":  "file:///C:/envs/a%20b.env",
		"C:drive-relative": "./C:drive-relative",
		"//server/share/a": "file://server/share/a",
		"foo:bar.env":      "./foo:bar.env",
		"file:name.env":    "./file:name.env",
		"a/b:c.env":        "a/b:c.env",
		"/tmp/a:b.env":     "/tmp/a:b.env",
	}
	for source, want := range cases {
		if got := sarifURI(source); got != want {
			t.Errorf("sarifURI(%q) = %q, want %q", source, got, want)
		}
	}
}

func TestSARIFColonPathsAreRelativeReferences(t *testing.T) {
	for _, source := range []string{"foo:bar.env", "C:foo.env", "file:name.env"} {
		u, err := url.Parse(sarifURI(source))
		if err != nil {
			t.Fatalf("sarifURI(%q) is not a valid URI reference: %v", source, err)
		}
		if u.Scheme != "" {
			t.Errorf("sarifURI(%q) = %q parses with scheme %q, want a relative reference", source, sarifURI(source), u.Scheme)
		}
	}
}

func TestSARIFStdinOmitsLocations(t *testing.T) {
	r := sampleReport(false)
	r.Input.Source = "-"
	var out bytes.Buffer
	if err := SARIF(&out, r, false); err != nil {
		t.Fatal(err)
	}
	var log struct {
		Runs []struct {
			Results []map[string]json.RawMessage `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(out.Bytes(), &log); err != nil {
		t.Fatal(err)
	}
	if len(log.Runs[0].Results) != 1 {
		t.Fatalf("results = %d, want 1", len(log.Runs[0].Results))
	}
	if _, ok := log.Runs[0].Results[0]["locations"]; ok {
		t.Fatalf("stdin SARIF result must omit locations: %s", out.String())
	}
}
