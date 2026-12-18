package nodedotenv

import (
	"strings"

	"github.com/dhjohan/EnvDrift/internal/core"
)

type Adapter struct{}

func New() Adapter {
	return Adapter{}
}

func (Adapter) ID() string {
	return "node-dotenv"
}

func (Adapter) Run(data []byte, baseEnv map[string]string) core.ProfileResult {
	src := decodeNodeUTF8(data)
	src = normalizeNewlines(src)
	parsed := parse(src)
	values := make(map[string]core.Value, len(parsed))
	for k, v := range parsed {
		state := core.StateString
		if v == "" {
			state = core.StateEmpty
		}
		values[k] = core.Value{State: state, Value: v}
	}
	return core.ProfileResult{
		Profile:  "node-dotenv",
		Accepted: true,
		Values:   values,
	}
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func isJSWhitespace(r rune) bool {
	switch r {
	case '\t', '\v', '\f', '\n', '\r', ' ', 0x00a0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

func isLineTerminator(r rune) bool {
	return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029
}

func isKeyChar(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '.' || r == '-'
}

func isQuote(r rune) bool {
	return r == '\'' || r == '"' || r == '`'
}

func jsTrim(s []rune) []rune {
	start := 0
	for start < len(s) && isJSWhitespace(s[start]) {
		start++
	}
	end := len(s)
	for end > start && isJSWhitespace(s[end-1]) {
		end--
	}
	return s[start:end]
}

func skipWS(s []rune, i int) int {
	for i < len(s) && isJSWhitespace(s[i]) {
		i++
	}
	return i
}

func nextLineStart(s []rune, i int) int {
	for i < len(s) {
		if isLineTerminator(s[i]) {
			return i + 1
		}
		i++
	}
	return len(s)
}

func parse(src string) map[string]string {
	out := map[string]string{}
	s := []rune(src)
	pos := 0
	for pos < len(s) {
		end, key, raw, ok := matchStatement(s, pos)
		if !ok {
			pos = nextLineStart(s, pos)
			continue
		}
		value := jsTrim(raw)
		var maybeQuote rune
		if len(value) > 0 {
			maybeQuote = value[0]
		}
		value = unquote(value)
		if maybeQuote == '"' {
			v := strings.ReplaceAll(string(value), `\n`, "\n")
			v = strings.ReplaceAll(v, `\r`, "\r")
			value = []rune(v)
		}
		if key != "__proto__" {
			out[key] = string(value)
		}
		pos = end
	}
	return out
}

func decodeNodeUTF8(data []byte) string {
	var b strings.Builder
	b.Grow(len(data))
	for i := 0; i < len(data); {
		r, size, valid := decodeSequence(data[i:])
		if !valid {
			b.WriteRune(0xFFFD)
			i += size
			continue
		}
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

func decodeSequence(data []byte) (rune, int, bool) {
	if len(data) == 0 {
		return 0, 0, false
	}
	b0 := data[0]
	if b0 < 0x80 {
		return rune(b0), 1, true
	}
	need := 0
	var r rune
	lo, hi := byte(0x80), byte(0xbf)
	switch {
	case b0 >= 0xc2 && b0 <= 0xdf:
		need = 1
		r = rune(b0 & 0x1f)
	case b0 >= 0xe0 && b0 <= 0xef:
		need = 2
		r = rune(b0 & 0x0f)
		if b0 == 0xe0 {
			lo = 0xa0
		}
		if b0 == 0xed {
			hi = 0x9f
		}
	case b0 >= 0xf0 && b0 <= 0xf4:
		need = 3
		r = rune(b0 & 0x07)
		if b0 == 0xf0 {
			lo = 0x90
		}
		if b0 == 0xf4 {
			hi = 0x8f
		}
	default:
		return 0, 1, false
	}
	consumed := 1
	for consumed <= need {
		if consumed >= len(data) {
			return 0, consumed, false
		}
		c := data[consumed]
		clo, chi := byte(0x80), byte(0xbf)
		if consumed == 1 {
			clo, chi = lo, hi
		}
		if c < clo || c > chi {
			return 0, consumed, false
		}
		r = r<<6 | rune(c&0x3f)
		consumed++
	}
	return r, consumed, true
}

func matchStatement(s []rune, start int) (end int, key string, raw []rune, ok bool) {
	i := skipWS(s, start)
	if hasPrefix(s, i, "export") && i+6 < len(s) && isJSWhitespace(s[i+6]) {
		if end, key, raw, ok := matchFromKey(s, skipWS(s, i+6)); ok {
			return end, key, raw, true
		}
	}
	return matchFromKey(s, i)
}

func matchFromKey(s []rune, i int) (end int, key string, raw []rune, ok bool) {
	keyStart := i
	for i < len(s) && isKeyChar(s[i]) {
		i++
	}
	if i == keyStart {
		return 0, "", nil, false
	}
	key = string(s[keyStart:i])
	sepEnd, ok := matchSeparator(s, i)
	if !ok {
		return 0, "", nil, false
	}
	if q := skipWS(s, sepEnd); q < len(s) && isQuote(s[q]) {
		if rawStart, rawEnd, matchEnd, qok := matchQuoted(s, sepEnd, q); qok {
			return matchEnd, key, s[rawStart:rawEnd], true
		}
	}
	return matchUnquoted(s, sepEnd, key)
}

func hasPrefix(s []rune, i int, prefix string) bool {
	for j, r := range prefix {
		if i+j >= len(s) || s[i+j] != r {
			return false
		}
	}
	return true
}

func matchSeparator(s []rune, i int) (int, bool) {
	j := skipWS(s, i)
	if j < len(s) && s[j] == '=' {
		return j + 1, true
	}
	if i < len(s) && s[i] == ':' && i+1 < len(s) && isJSWhitespace(s[i+1]) {
		return i + 2, true
	}
	return 0, false
}

func matchQuoted(s []rune, sepEnd, quoteStart int) (rawStart, rawEnd, matchEnd int, ok bool) {
	quote := s[quoteStart]
	stopIdx := -1
	for j := quoteStart + 1; j < len(s); j++ {
		if s[j] == quote && s[j-1] != '\\' {
			stopIdx = j
			break
		}
	}
	if stopIdx != -1 {
		if me, tok := trailing(s, stopIdx+1); tok {
			return sepEnd, stopIdx + 1, me, true
		}
	}
	limit := stopIdx
	if limit == -1 {
		limit = len(s)
	}
	for j := limit - 1; j > quoteStart; j-- {
		if s[j] == quote && s[j-1] == '\\' {
			if me, tok := trailing(s, j+1); tok {
				return sepEnd, j + 1, me, true
			}
		}
	}
	return 0, 0, 0, false
}

func matchUnquoted(s []rune, sepEnd int, key string) (end int, keyOut string, raw []rune, ok bool) {
	e := sepEnd
	for e < len(s) && s[e] != '#' && s[e] != '\n' {
		e++
	}
	me, ok := trailing(s, e)
	if !ok {
		return 0, "", nil, false
	}
	return me, key, s[sepEnd:e], true
}

func trailing(s []rune, w int) (int, bool) {
	wEnd := skipWS(s, w)
	if wEnd < len(s) && s[wEnd] == '#' {
		e := wEnd
		for e < len(s) && !isLineTerminator(s[e]) {
			e++
		}
		return e, true
	}
	for t := w; t < wEnd; t++ {
		if isLineTerminator(s[t]) {
			return t, true
		}
	}
	if wEnd == len(s) {
		return len(s), true
	}
	if isLineTerminator(s[wEnd]) {
		return wEnd, true
	}
	return 0, false
}

func unquote(v []rune) []rune {
	out := append([]rune(nil), v...)
	i := 0
	for i < len(out) {
		if isQuote(out[i]) {
			q := out[i]
			closeIdx := -1
			for j := len(out) - 1; j > i; j-- {
				if out[j] == q && (j+1 == len(out) || isLineTerminator(out[j+1])) {
					closeIdx = j
					break
				}
			}
			if closeIdx != -1 {
				out = append(out[:i], append(out[i+1:closeIdx], out[closeIdx+1:]...)...)
				i = closeIdx - 1
				if i < len(out) && isLineTerminator(out[i]) {
					i++
				}
				continue
			}
		}
		i = nextLineStart(out, i)
	}
	return out
}
