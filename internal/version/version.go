package version

import (
	"regexp"
	"runtime/debug"
	"strings"
)

const Default = "0.1.0-dev"

var Version = Default

var semverRE = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

func Current() string {
	return resolve(Version, buildVersion())
}

func resolve(injected, built string) string {
	if injected != "" && injected != Default {
		return injected
	}
	if tag, ok := strings.CutPrefix(built, "v"); ok && semverRE.MatchString(tag) {
		return tag
	}
	return Default
}

func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}
