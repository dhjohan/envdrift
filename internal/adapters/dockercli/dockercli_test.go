package dockercli

import (
	"strings"
	"testing"

	"github.com/dhjohan/EnvDrift/internal/core"
)

var _ core.Profile = New()

func TestAdapterID(t *testing.T) {
	if got := New().ID(); got != "docker-cli" {
		t.Fatalf("ID() = %q, want %q", got, "docker-cli")
	}
}

func TestRunBasicPairs(t *testing.T) {
	result := New().Run([]byte("ALPHA=one\nBETA=two\n"), nil)

	if !result.Accepted {
		t.Fatalf("Accepted = false, want true (diagnostic: %s)", result.Diagnostic)
	}
	if result.Profile != "docker-cli" {
		t.Fatalf("Profile = %q, want %q", result.Profile, "docker-cli")
	}
	if result.Diagnostic != "" {
		t.Fatalf("Diagnostic = %q, want empty", result.Diagnostic)
	}

	assertValues(t, result.Values, map[string]core.Value{
		"ALPHA": {State: core.StateString, Value: "one"},
		"BETA":  {State: core.StateString, Value: "two"},
	})
}

func TestRunBareKeyUsesBaseEnvHit(t *testing.T) {
	result := New().Run([]byte("HOST\n"), map[string]string{"HOST": "localhost"})

	if !result.Accepted {
		t.Fatalf("Accepted = false, want true (diagnostic: %s)", result.Diagnostic)
	}

	assertValues(t, result.Values, map[string]core.Value{
		"HOST": {State: core.StateString, Value: "localhost"},
	})
}

func TestRunBareKeyWithBaseEnvMissIsMissing(t *testing.T) {
	result := New().Run([]byte("HOST\n"), map[string]string{"OTHER": "x"})

	if !result.Accepted {
		t.Fatalf("Accepted = false, want true (diagnostic: %s)", result.Diagnostic)
	}
	if result.Values == nil {
		t.Fatal("Values is nil, want non-nil map")
	}
	if len(result.Values) != 0 {
		t.Fatalf("Values = %v, want empty map", result.Values)
	}
	if _, ok := result.Values["HOST"]; ok {
		t.Fatal("HOST must be absent from Values when the base environment lookup misses")
	}
}

func TestRunEmptyValueIsEmptyState(t *testing.T) {
	result := New().Run([]byte("EMPTY=\n"), nil)

	if !result.Accepted {
		t.Fatalf("Accepted = false, want true (diagnostic: %s)", result.Diagnostic)
	}

	assertValues(t, result.Values, map[string]core.Value{
		"EMPTY": {State: core.StateEmpty, Value: ""},
	})
}

func TestRunRejectsKeyContainingSpace(t *testing.T) {
	result := New().Run([]byte("BAD KEY=value\n"), nil)

	if result.Accepted {
		t.Fatal("Accepted = true, want false")
	}
	if result.Profile != "docker-cli" {
		t.Fatalf("Profile = %q, want %q", result.Profile, "docker-cli")
	}
	if result.Diagnostic == "" {
		t.Fatal("Diagnostic is empty, want non-empty")
	}
	if result.Values == nil {
		t.Fatal("Values is nil, want non-nil empty map")
	}
	if len(result.Values) != 0 {
		t.Fatalf("Values = %v, want empty map", result.Values)
	}
}

func TestRunPreservesValueExactly(t *testing.T) {
	result := New().Run([]byte("KEY=  spaced value  \nEQ=a=b\n"), nil)

	if !result.Accepted {
		t.Fatalf("Accepted = false, want true (diagnostic: %s)", result.Diagnostic)
	}

	assertValues(t, result.Values, map[string]core.Value{
		"KEY": {State: core.StateString, Value: "  spaced value  "},
		"EQ":  {State: core.StateString, Value: "a=b"},
	})
}

func TestRunDiagnosticOmitsRawValue(t *testing.T) {
	result := New().Run([]byte("=supersecret\n"), nil)

	if result.Accepted {
		t.Fatal("Accepted = true, want false")
	}
	if strings.Contains(result.Diagnostic, "supersecret") {
		t.Fatalf("Diagnostic leaked a raw input value: %q", result.Diagnostic)
	}
}

func TestRunDiagnosticHasNoControlCharacters(t *testing.T) {
	result := New().Run([]byte("BAD\tKEY=value\n"), nil)

	if result.Accepted {
		t.Fatal("Accepted = true, want false")
	}
	if strings.ContainsAny(result.Diagnostic, "\r\n\t\x1b") {
		t.Fatalf("Diagnostic contains control characters: %q", result.Diagnostic)
	}
}

func TestDecodeLinesSkipsLineWithoutSeparator(t *testing.T) {
	got := decodeLines([]string{"A=1", "NO_SEPARATOR", "B="})

	assertValues(t, got, map[string]core.Value{
		"A": {State: core.StateString, Value: "1"},
		"B": {State: core.StateEmpty, Value: ""},
	})
}

func assertValues(t *testing.T, got map[string]core.Value, want map[string]core.Value) {
	t.Helper()

	if got == nil {
		t.Fatal("Values is nil, want non-nil map")
	}
	if len(got) != len(want) {
		t.Fatalf("len(Values) = %d, want %d (Values: %v)", len(got), len(want), got)
	}
	for key, wantValue := range want {
		gotValue, ok := got[key]
		if !ok {
			t.Fatalf("Values[%q] is missing", key)
		}
		if gotValue != wantValue {
			t.Fatalf("Values[%q] = %+v, want %+v", key, gotValue, wantValue)
		}
	}
}
