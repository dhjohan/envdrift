package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dhjohan/EnvDrift/internal/adapters/compose"
	"github.com/dhjohan/EnvDrift/internal/adapters/dockercli"
	"github.com/dhjohan/EnvDrift/internal/adapters/nodedotenv"
	"github.com/dhjohan/EnvDrift/internal/adapters/pythondotenv"
	"github.com/dhjohan/EnvDrift/internal/compare"
	"github.com/dhjohan/EnvDrift/internal/core"
	"github.com/dhjohan/EnvDrift/internal/input"
	"github.com/dhjohan/EnvDrift/internal/report"
	"github.com/dhjohan/EnvDrift/internal/version"
	"github.com/dhjohan/EnvDrift/profiles"
)

const (
	ExitOK          = 0
	ExitDrift       = 1
	ExitError       = 2
	ExitIncomplete  = 3
	ExitAllRejected = 4
)

const usage = `envdrift - compare how four pinned dotenv implementations parse the same file

Usage:
  envdrift check <file|-> [flags]   compare certified profiles for one env file
  envdrift profiles                 list certified profiles and pinned upstream versions
  envdrift version                  print the EnvDrift version
  envdrift help                     show this help

Flags for check:
  --profiles a,b,c     profiles to compare (default all four)
  --format text|json|sarif  report format (default text)
  --out FILE           write the report to FILE instead of stdout (- for stdout)
  --base-env FILE      JSON object of string values used as the base environment
  --only-key KEY       report findings for one key only
  --ignore RULE:KEY    suppress one finding (repeatable; empty KEY for file findings)
  --show-values        include concrete values in the report (redaction off)
  --fail-on drift|never  exit 1 on drift (default drift)
  --pretty             pretty-print JSON
  --max-bytes N        input size limit (default 1048576)
`

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ExitError
	}
	switch args[0] {
	case "version":
		fmt.Fprintf(stdout, "envdrift version %s\n", version.Current())
		return ExitOK
	case "profiles":
		return runProfiles(stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return ExitOK
	default:
		fmt.Fprintf(stderr, "envdrift: unknown command %q\n\n%s", args[0], usage)
		return ExitError
	}
}

func runProfiles(stdout, stderr io.Writer) int {
	m, err := profiles.Load()
	if err != nil {
		fmt.Fprintf(stderr, "envdrift: %v\n", err)
		return ExitError
	}
	for _, p := range m.Profiles {
		fmt.Fprintf(stdout, "%-14s %-42s %-9s @ %s (%s)\n",
			p.ID, p.Upstream.Repository, p.Upstream.Release, shortCommit(p.Upstream.Commit), p.License.SPDX)
	}
	return ExitOK
}

func shortCommit(commit string) string {
	if len(commit) <= 12 {
		return commit
	}
	return commit[:12]
}

func knownRule(rule string) bool {
	switch rule {
	case core.RuleParseAcceptanceDrift, core.RuleKeyPresenceDrift, core.RuleNullnessDrift, core.RuleValueDrift, core.RuleAnalysisIncomplete:
		return true
	}
	return false
}

func fileLevelRule(rule string) bool {
	return rule == core.RuleParseAcceptanceDrift || rule == core.RuleAnalysisIncomplete
}

func validIgnoreKey(rule, key string) bool {
	if fileLevelRule(rule) {
		return key == ""
	}
	return key != ""
}

func adapterRegistry() map[string]core.Profile {
	return map[string]core.Profile{
		"docker-cli":    dockercli.New(),
		"compose":       compose.New(),
		"node-dotenv":   nodedotenv.New(),
		"python-dotenv": pythondotenv.New(),
	}
}

func releasesFromManifest() (map[string]report.Release, error) {
	m, err := profiles.Load()
	if err != nil {
		return nil, err
	}
	out := make(map[string]report.Release, len(m.Profiles))
	for _, p := range m.Profiles {
		out[p.ID] = report.Release{Release: p.Upstream.Release, Commit: p.Upstream.Commit}
	}
	return out, nil
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	profilesFlag := fs.String("profiles", "docker-cli,compose,node-dotenv,python-dotenv", "profiles to compare")
	format := fs.String("format", "text", "report format")
	out := fs.String("out", "", "write report to file")
	baseEnvPath := fs.String("base-env", "", "base environment JSON file")
	onlyKey := fs.String("only-key", "", "report findings for one key only")
	var ignore multiFlag
	fs.Var(&ignore, "ignore", "suppress one finding RULE:KEY")
	showValues := fs.Bool("show-values", false, "include concrete values")
	failOn := fs.String("fail-on", "drift", "drift or never")
	pretty := fs.Bool("pretty", false, "pretty-print JSON")
	maxBytes := fs.Int64("max-bytes", input.DefaultMaxBytes, "input size limit")
	file := ""
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return ExitError
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		if file != "" {
			fmt.Fprintln(stderr, "envdrift: usage: envdrift check <file|-> [flags]")
			return ExitError
		}
		file = rest[0]
		args = rest[1:]
	}
	if file == "" {
		fmt.Fprintln(stderr, "envdrift: usage: envdrift check <file|-> [flags]")
		return ExitError
	}
	if *format != "text" && *format != "json" && *format != "sarif" {
		fmt.Fprintf(stderr, "envdrift: unsupported format %q (text, json, and sarif are implemented)\n", *format)
		return ExitError
	}
	if *failOn != "drift" && *failOn != "never" {
		fmt.Fprintf(stderr, "envdrift: --fail-on must be drift or never\n")
		return ExitError
	}
	if *maxBytes <= 0 {
		fmt.Fprintln(stderr, "envdrift: --max-bytes must be positive")
		return ExitError
	}
	for _, entry := range ignore {
		rule, key, found := strings.Cut(entry, ":")
		if !found || !knownRule(rule) || !validIgnoreKey(rule, key) {
			fmt.Fprintf(stderr, "envdrift: invalid --ignore %q (want RULE_ID:KEY; empty KEY for file-level findings)\n", entry)
			return ExitError
		}
	}
	if *showValues {
		fmt.Fprintln(stderr, "envdrift: warning: --show-values is enabled; the report may contain secrets")
	}
	seen := map[string]struct{}{}
	profileIDs := []string{}
	for _, id := range strings.Split(*profilesFlag, ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		profileIDs = append(profileIDs, id)
	}
	if len(profileIDs) == 0 {
		fmt.Fprintln(stderr, "envdrift: at least one profile is required")
		return ExitError
	}
	registry := adapterRegistry()
	for _, id := range profileIDs {
		if _, ok := registry[id]; !ok {
			fmt.Fprintf(stderr, "envdrift: unknown profile %q\n", id)
			return ExitError
		}
	}

	baseEnv, err := input.LoadBaseEnv(*baseEnvPath)
	if err != nil {
		fmt.Fprintf(stderr, "envdrift: %v\n", err)
		return ExitError
	}

	src, err := input.Load(file, nil, *maxBytes)
	incomplete := false
	incompleteDiag := ""
	if err != nil {
		if !input.IsIncomplete(err) {
			fmt.Fprintf(stderr, "envdrift: %v\n", err)
			return ExitError
		}
		incomplete = true
		incompleteDiag = err.Error()
	}

	results := []core.ProfileResult{}
	if incomplete {
		for _, id := range profileIDs {
			results = append(results, core.ProfileResult{
				Profile:    id,
				Accepted:   false,
				Diagnostic: "analysis not performed: " + incompleteDiag,
				Values:     map[string]core.Value{},
			})
		}
	} else {
		for _, id := range profileIDs {
			results = append(results, registry[id].Run(src.Data, baseEnv))
		}
	}

	findings := compare.Compare(results, compare.Options{
		OnlyKey:     *onlyKey,
		Ignore:      ignore,
		FailOnNever: *failOn == "never",
	})
	if incomplete {
		findings = []core.Finding{{
			RuleID:     core.RuleAnalysisIncomplete,
			Key:        "",
			PerProfile: map[string]core.ProfileKeyState{},
			Detail:     incompleteDiag,
		}}
	}
	code := compare.ExitCode(results, findings, incomplete, *failOn == "never")

	releases, err := releasesFromManifest()
	if err != nil {
		fmt.Fprintf(stderr, "envdrift: %v\n", err)
		return ExitError
	}

	r := report.Report{
		ToolVersion: version.Current(),
		Input: report.Input{
			Source:       file,
			DigestSHA256: src.Digest,
			SizeBytes:    src.SizeBytes,
			Encoding:     src.Encoding,
			LineEnding:   src.LineEnding,
		},
		Options: report.Options{
			Profiles:        profileIDs,
			Format:          *format,
			ShowValues:      *showValues,
			FailOn:          *failOn,
			OnlyKey:         *onlyKey,
			Ignore:          ignore,
			BaseEnvProvided: *baseEnvPath != "",
			BaseEnvKeyCount: len(baseEnv),
		},
		Results:  results,
		Findings: findings,
		Releases: releases,
		ExitCode: code,
	}

	var w io.Writer = stdout
	if *out != "" && *out != "-" {
		if err := writeReportFile(*out, *format, *pretty, r); err != nil {
			fmt.Fprintf(stderr, "envdrift: %v\n", err)
			return ExitError
		}
		return code
	}
	switch *format {
	case "json":
		err = report.JSON(w, r, *pretty)
	case "sarif":
		err = report.SARIF(w, r, *pretty)
	default:
		err = report.Text(w, r)
	}
	if err != nil {
		fmt.Fprintf(stderr, "envdrift: write report: %v\n", err)
		return ExitError
	}
	return code
}

func writeReportFile(path, format string, pretty bool, r report.Report) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".envdrift-report-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	switch format {
	case "json":
		err = report.JSON(tmp, r, pretty)
	case "sarif":
		err = report.SARIF(tmp, r, pretty)
	default:
		err = report.Text(tmp, r)
	}
	if err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	return nil
}
