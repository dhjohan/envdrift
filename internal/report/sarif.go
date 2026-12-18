package report

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dhjohan/EnvDrift/internal/core"
)

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool       sarifTool       `json:"tool"`
	Results    []sarifResult   `json:"results"`
	Properties sarifProperties `json:"properties"`
}

type sarifProperties struct {
	ExitCode int `json:"exitCode"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	ShortDescription sarifText         `json:"shortDescription"`
	FullDescription  sarifText         `json:"fullDescription"`
	DefaultConfig    sarifDefaultLevel `json:"defaultConfiguration"`
}

type sarifDefaultLevel struct {
	Level string `json:"level"`
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	Level     string          `json:"level"`
	Message   sarifText       `json:"message"`
	Locations []sarifLocation `json:"locations,omitempty"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

var sarifRuleDescriptions = map[string][2]string{
	core.RuleParseAcceptanceDrift: {
		"Parse acceptance drift",
		"Selected readers disagree on whether the input parses at all. Deployment behavior will differ by reader.",
	},
	core.RuleKeyPresenceDrift: {
		"Key presence drift",
		"A key is returned by some readers and omitted by others. Compare only accepted parses.",
	},
	core.RuleNullnessDrift: {
		"Nullness drift",
		"A key has a null value for some readers and a concrete or missing value for others.",
	},
	core.RuleValueDrift: {
		"Value drift",
		"Concrete values for the same key differ exactly between readers.",
	},
	core.RuleAnalysisIncomplete: {
		"Analysis incomplete",
		"Input or environment could not be analyzed to the certified envelope; no compatibility verdict is made.",
	},
}

func sarifRules() []sarifRule {
	ids := make([]string, 0, len(sarifRuleDescriptions))
	for id := range sarifRuleDescriptions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	rules := make([]sarifRule, 0, len(ids))
	for _, id := range ids {
		d := sarifRuleDescriptions[id]
		rules = append(rules, sarifRule{
			ID:               id,
			Name:             d[0],
			ShortDescription: sarifText{Text: d[0]},
			FullDescription:  sarifText{Text: d[1]},
			DefaultConfig:    sarifDefaultLevel{Level: "error"},
		})
	}
	return rules
}

func sarifURI(source string) string {
	if source == "" || source == "-" {
		return ""
	}
	p := filepath.ToSlash(source)
	if len(p) >= 3 && p[1] == ':' && p[2] == '/' && isASCIILetter(p[0]) {
		return "file://" + (&url.URL{Path: "/" + p}).EscapedPath()
	}
	if strings.HasPrefix(p, "//") {
		return "file:" + (&url.URL{Path: p}).EscapedPath()
	}
	if strings.Contains(firstSegment(p), ":") {
		p = "./" + p
	}
	return (&url.URL{Path: p}).EscapedPath()
}

func firstSegment(p string) string {
	if i := strings.IndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return p
}

func isASCIILetter(r byte) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func SARIF(w io.Writer, r Report, pretty bool) error {
	results := make([]sarifResult, 0, len(r.Findings))
	uri := sarifURI(r.Input.Source)
	for _, f := range r.Findings {
		if f.Ignored {
			continue
		}
		var locations []sarifLocation
		if uri != "" {
			locations = []sarifLocation{{
				PhysicalLocation: sarifPhysicalLocation{
					ArtifactLocation: sarifArtifactLocation{URI: uri},
				},
			}}
		}
		results = append(results, sarifResult{
			RuleID:    f.RuleID,
			Level:     "error",
			Message:   sarifText{Text: sarifMessage(r, f)},
			Locations: locations,
		})
	}
	log := sarifLog{
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Version: "2.1.0",
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name:           "envdrift",
				Version:        r.ToolVersion,
				InformationURI: "https://github.com/dhjohan/EnvDrift",
				Rules:          sarifRules(),
			}},
			Results:    results,
			Properties: sarifProperties{ExitCode: r.ExitCode},
		}},
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if pretty {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(log)
}

func sarifMessage(r Report, f core.Finding) string {
	msg := f.RuleID
	if f.Key != "" {
		msg = fmt.Sprintf("%s for key %q", sarifRuleDescriptions[f.RuleID][0], sanitizeText(f.Key))
	}
	states := ""
	for _, pid := range sortedKeys(f.PerProfile) {
		if states != "" {
			states += ", "
		}
		states += pid + "=" + describeState(r, pid, f.Key, f.PerProfile[pid])
	}
	if states != "" {
		msg += " (" + states + ")"
	}
	return msg
}
