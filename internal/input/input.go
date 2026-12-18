package input

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"unicode/utf8"
)

type ErrorKind int

const (
	KindIO ErrorKind = iota
	KindConfig
	KindIncomplete
)

type Error struct {
	Kind ErrorKind
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func ioError(format string, args ...any) *Error {
	return &Error{Kind: KindIO, Msg: fmt.Sprintf(format, args...)}
}

func configError(format string, args ...any) *Error {
	return &Error{Kind: KindConfig, Msg: fmt.Sprintf(format, args...)}
}

func incompleteError(format string, args ...any) *Error {
	return &Error{Kind: KindIncomplete, Msg: fmt.Sprintf(format, args...)}
}

func IsIncomplete(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Kind == KindIncomplete
}

const (
	DefaultMaxBytes int64 = 1 << 20
	MaxBaseEnvBytes int64 = 1 << 20
)

type Source struct {
	Data       []byte
	Digest     string
	SizeBytes  int64
	Encoding   string
	LineEnding string
}

func readLimit(maxBytes int64) int64 {
	if maxBytes == math.MaxInt64 {
		return maxBytes
	}
	return maxBytes + 1
}

func Load(path string, stdin io.Reader, maxBytes int64) (Source, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	limit := readLimit(maxBytes)
	var data []byte
	var size int64
	if path == "-" {
		if stdin == nil {
			stdin = os.Stdin
		}
		b, err := io.ReadAll(io.LimitReader(stdin, limit))
		if err != nil {
			return Source{}, ioError("read stdin: %v", err)
		}
		data = b
		size = int64(len(b))
	} else {
		st, err := os.Stat(path)
		if err != nil {
			return Source{}, ioError("stat %s: %v", path, err)
		}
		if !st.Mode().IsRegular() {
			return Source{}, ioError("input %s is not a regular file", path)
		}
		size = st.Size()
		f, err := os.Open(path)
		if err != nil {
			return Source{}, ioError("open %s: %v", path, err)
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, limit))
		if err != nil {
			return Source{}, ioError("read %s: %v", path, err)
		}
		data = b
	}
	src := Source{Data: data, SizeBytes: size}
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		src.Encoding = "utf-8-bom"
	} else {
		src.Encoding = "utf-8"
	}
	src.LineEnding = detectLineEndings(data)
	if int64(len(data)) > maxBytes {
		return src, incompleteError("input exceeds the %d byte limit; pass --max-bytes to override", maxBytes)
	}
	sum := sha256.Sum256(data)
	src.Digest = hex.EncodeToString(sum[:])
	if !utf8.Valid(data) {
		src.Encoding = "unknown"
		return src, incompleteError("input is not valid UTF-8")
	}
	return src, nil
}

func detectLineEndings(data []byte) string {
	crlf := bytes.Count(data, []byte("\r\n"))
	lf := bytes.Count(data, []byte("\n")) - crlf
	cr := bytes.Count(data, []byte("\r")) - crlf
	kinds := 0
	if crlf > 0 {
		kinds++
	}
	if lf > 0 {
		kinds++
	}
	if cr > 0 {
		kinds++
	}
	if kinds > 1 {
		return "mixed"
	}
	if crlf > 0 {
		return "crlf"
	}
	if lf > 0 {
		return "lf"
	}
	if cr > 0 {
		return "cr"
	}
	return "lf"
}

func LoadBaseEnv(path string) (map[string]string, error) {
	if path == "" {
		return map[string]string{}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ioError("read base env: %v", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxBaseEnvBytes+1))
	if err != nil {
		return nil, ioError("read base env: %v", err)
	}
	if int64(len(data)) > MaxBaseEnvBytes {
		return nil, configError("base env exceeds the %d byte limit", MaxBaseEnvBytes)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, configError("base env must be a JSON object of string values: %v", err)
	}
	if raw == nil {
		return nil, configError("base env must be a JSON object of string values")
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if k == "" || strings.ContainsAny(k, "=\x00") {
			return nil, configError("base env key %q is invalid", k)
		}
		var sp *string
		if err := json.Unmarshal(v, &sp); err != nil || sp == nil {
			return nil, configError("base env value for %q must be a JSON string", k)
		}
		if strings.ContainsRune(*sp, 0) {
			return nil, configError("base env value for %q contains NUL", k)
		}
		out[k] = *sp
	}
	return out, nil
}
