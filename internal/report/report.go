package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/dhjohan/EnvDrift/internal/core"
)

type Input struct {
	Source       string
	DigestSHA256 string
	SizeBytes    int64
	Encoding     string
	LineEnding   string
}

type Options struct {
	Profiles        []string
	Format          string
	ShowValues      bool
	FailOn          string
	OnlyKey         string
	Ignore          []string
	BaseEnvProvided bool
	BaseEnvKeyCount int
}

type Release struct {
	Release string
	Commit  string
}

type Report struct {
	ToolVersion string
	Input       Input
	Options     Options
	Results     []core.ProfileResult
	Findings    []core.Finding
	Releases    map[string]Release
	ExitCode    int
}

type jsonTool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type jsonInput struct {
	Source       string `json:"source"`
	DigestSHA256 string `json:"digestSha256"`
	SizeBytes    int64  `json:"sizeBytes"`
	Encoding     string `json:"encoding"`
	LineEnding   string `json:"lineEnding"`
}

type jsonOptions struct {
	Profiles        []string `json:"profiles"`
	Format          string   `json:"format"`
	ShowValues      bool     `json:"showValues"`
	FailOn          string   `json:"failOn"`
	OnlyKey         string   `json:"onlyKey"`
	Ignore          []string `json:"ignore"`
	BaseEnvProvided bool     `json:"baseEnvProvided"`
	BaseEnvKeyCount int      `json:"baseEnvKeyCount"`
}

type jsonProfile struct {
	ID         string  `json:"id"`
	Release    string  `json:"release"`
	Commit     string  `json:"commit"`
	Accepted   bool    `json:"accepted"`
	KeyCount   int     `json:"keyCount"`
	Diagnostic *string `json:"diagnostic"`
}

type jsonProfileState struct {
	State       core.ValueState `json:"state"`
	Accepted    *bool           `json:"accepted,omitempty"`
	ValueLength *int            `json:"valueLength,omitempty"`
	Value       *string         `json:"value,omitempty"`
}

type jsonFinding struct {
	RuleID   string                      `json:"ruleId"`
	Key      *string                     `json:"key"`
	Profiles map[string]jsonProfileState `json:"profiles"`
	Ignored  bool                        `json:"ignored"`
	Detail   string                      `json:"detail,omitempty"`
}

type jsonSummary struct {
	FindingCount int            `json:"findingCount"`
	IgnoredCount int            `json:"ignoredCount"`
	ByRuleID     map[string]int `json:"byRuleId"`
	ExitCode     int            `json:"exitCode"`
}

type jsonReport struct {
	SchemaVersion int           `json:"schemaVersion"`
	Tool          jsonTool      `json:"tool"`
	Input         jsonInput     `json:"input"`
	Options       jsonOptions   `json:"options"`
	Profiles      []jsonProfile `json:"profiles"`
	Findings      []jsonFinding `json:"findings"`
	Summary       jsonSummary   `json:"summary"`
}

func valueFor(r Report, profile, key string) (string, bool) {
	for _, res := range r.Results {
		if res.Profile == profile {
			v, ok := res.Values[key]
			return v.Value, ok
		}
	}
	return "", false
}

func buildJSON(r Report) jsonReport {
	jr := jsonReport{
		SchemaVersion: 1,
		Tool:          jsonTool{Name: "envdrift", Version: r.ToolVersion},
		Input: jsonInput{
			Source:       r.Input.Source,
			DigestSHA256: r.Input.DigestSHA256,
			SizeBytes:    r.Input.SizeBytes,
			Encoding:     r.Input.Encoding,
			LineEnding:   r.Input.LineEnding,
		},
		Options: jsonOptions{
			Profiles:        nonNilStrings(r.Options.Profiles),
			Format:          r.Options.Format,
			ShowValues:      r.Options.ShowValues,
			FailOn:          r.Options.FailOn,
			OnlyKey:         r.Options.OnlyKey,
			Ignore:          nonNilStrings(r.Options.Ignore),
			BaseEnvProvided: r.Options.BaseEnvProvided,
			BaseEnvKeyCount: r.Options.BaseEnvKeyCount,
		},
		Profiles: []jsonProfile{},
		Findings: []jsonFinding{},
	}
	for _, res := range r.Results {
		rel := r.Releases[res.Profile]
		jp := jsonProfile{
			ID:       res.Profile,
			Release:  rel.Release,
			Commit:   rel.Commit,
			Accepted: res.Accepted,
		}
		if res.Accepted {
			jp.KeyCount = len(res.Values)
		}
		if res.Diagnostic != "" {
			d := res.Diagnostic
			jp.Diagnostic = &d
		}
		jr.Profiles = append(jr.Profiles, jp)
	}
	summary := jsonSummary{ByRuleID: map[string]int{}, ExitCode: r.ExitCode}
	for _, f := range r.Findings {
		jf := jsonFinding{
			RuleID:   f.RuleID,
			Profiles: map[string]jsonProfileState{},
			Ignored:  f.Ignored,
			Detail:   f.Detail,
		}
		if f.Key != "" {
			k := f.Key
			jf.Key = &k
		}
		for pid, ps := range f.PerProfile {
			js := jsonProfileState{State: ps.State, Accepted: ps.Accepted}
			if ps.State == core.StateString {
				if v, ok := valueFor(r, pid, f.Key); ok {
					n := len(v)
					js.ValueLength = &n
					if r.Options.ShowValues {
						vv := v
						js.Value = &vv
					}
				}
			}
			jf.Profiles[pid] = js
		}
		jr.Findings = append(jr.Findings, jf)
		if f.Ignored {
			summary.IgnoredCount++
			continue
		}
		summary.FindingCount++
		summary.ByRuleID[f.RuleID]++
	}
	jr.Summary = summary
	return jr
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func JSON(w io.Writer, r Report, pretty bool) error {
	jr := buildJSON(r)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if pretty {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(jr)
}

func Text(w io.Writer, r Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "envdrift %s\n", r.ToolVersion)
	for _, f := range r.Findings {
		label := f.RuleID
		if f.Key != "" {
			label += " " + sanitizeText(f.Key)
		}
		if f.Ignored {
			label += " (ignored)"
		}
		b.WriteString(label + "\n")
		for _, pid := range sortedKeys(f.PerProfile) {
			ps := f.PerProfile[pid]
			fmt.Fprintf(&b, "  %s=%s", pid, describeState(r, pid, f.Key, ps))
			b.WriteString("\n")
		}
		if f.Detail != "" {
			fmt.Fprintf(&b, "  %s\n", sanitizeText(f.Detail))
		}
	}
	diags := make([]core.ProfileResult, 0, len(r.Results))
	for _, res := range r.Results {
		if res.Diagnostic != "" {
			diags = append(diags, res)
		}
	}
	sort.Slice(diags, func(i, j int) bool { return diags[i].Profile < diags[j].Profile })
	if len(diags) > 0 {
		b.WriteString("diagnostics:\n")
		for _, res := range diags {
			fmt.Fprintf(&b, "  %s: %s\n", sanitizeText(res.Profile), sanitizeText(res.Diagnostic))
		}
	}
	count, ignored := 0, 0
	for _, f := range r.Findings {
		if f.Ignored {
			ignored++
		} else {
			count++
		}
	}
	fmt.Fprintf(&b, "%d findings (%d ignored), exit %d\n", count, ignored, r.ExitCode)
	_, err := io.WriteString(w, b.String())
	return err
}

func sortedKeys(m map[string]core.ProfileKeyState) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sanitizeText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f):
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func describeState(r Report, pid, key string, ps core.ProfileKeyState) string {
	if ps.Accepted != nil && !*ps.Accepted {
		return "rejected"
	}
	switch ps.State {
	case core.StateString:
		v, _ := valueFor(r, pid, key)
		if r.Options.ShowValues {
			return fmt.Sprintf("string(%q)", v)
		}
		return fmt.Sprintf("string(len=%d)", len(v))
	default:
		return string(ps.State)
	}
}
