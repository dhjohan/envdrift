package dockercli

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/docker/cli/pkg/kvfile"

	"github.com/dhjohan/EnvDrift/internal/core"
)

const profileID = "docker-cli"

const redacted = "<redacted>"

const noNameMarker = "no variable name on line '"

const utf8ErrorMarker = "invalid utf8 bytes at line "

type Adapter struct{}

func New() Adapter {
	return Adapter{}
}

func (Adapter) ID() string {
	return profileID
}

func (Adapter) Run(data []byte, baseEnv map[string]string) core.ProfileResult {
	lookup := func(key string) (string, bool) {
		value, ok := baseEnv[key]
		return value, ok
	}

	lines, err := kvfile.ParseFromReader(bytes.NewReader(data), lookup)
	if err != nil {
		return core.ProfileResult{
			Profile:    profileID,
			Accepted:   false,
			Diagnostic: sanitizeDiagnostic(err.Error()),
			Values:     map[string]core.Value{},
		}
	}

	return core.ProfileResult{
		Profile:  profileID,
		Accepted: true,
		Values:   decodeLines(lines),
	}
}

func decodeLines(lines []string) map[string]core.Value {
	values := make(map[string]core.Value, len(lines))
	for _, line := range lines {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		state := core.StateString
		if value == "" {
			state = core.StateEmpty
		}
		values[key] = core.Value{State: state, Value: value}
	}
	return values
}

func sanitizeDiagnostic(msg string) string {
	msg = escapeControlChars(msg)
	msg = redactEchoedLine(msg)
	return redactByteList(msg)
}

func escapeControlChars(msg string) string {
	var b strings.Builder
	b.Grow(len(msg))
	for _, r := range msg {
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

func redactEchoedLine(msg string) string {
	idx := strings.Index(msg, noNameMarker)
	if idx < 0 {
		return msg
	}
	rest := msg[idx+len(noNameMarker):]
	eq := strings.IndexByte(rest, '=')
	if eq < 0 {
		return msg
	}
	return msg[:idx+len(noNameMarker)+eq+1] + redacted + "'"
}

func redactByteList(msg string) string {
	idx := strings.Index(msg, utf8ErrorMarker)
	if idx < 0 {
		return msg
	}
	rest := msg[idx+len(utf8ErrorMarker):]
	listStart := strings.IndexByte(rest, '[')
	if listStart < 0 {
		return msg
	}
	return msg[:idx+len(utf8ErrorMarker)+listStart] + "[" + redacted + "]"
}
