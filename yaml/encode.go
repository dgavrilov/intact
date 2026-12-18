package yaml

import (
	"bytes"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dgavrilov/intact"
)

// appendYAML writes a normalized value on one line, including in flow collections.
func appendYAML(dst []byte, value any, style byte) ([]byte, error) {
	switch v := value.(type) {
	case nil:
		return append(dst, "null"...), nil
	case bool:
		return strconv.AppendBool(dst, v), nil
	case int64:
		return strconv.AppendInt(dst, v, 10), nil
	case float64:
		return appendFloat(dst, v), nil
	case string:
		return appendString(dst, v, style), nil
	case time.Time:
		dst = append(dst, "!<"+yamlTag+"timestamp> "...)
		return appendTimestamp(dst, v, style), nil
	case []any:
		dst = append(dst, '[')
		for i, child := range v {
			if i != 0 {
				dst = append(dst, ',', ' ')
			}
			var err error
			dst, err = appendYAML(dst, child, 0)
			if err != nil {
				return nil, err
			}
		}
		return append(dst, ']'), nil
	case map[string]any:
		dst = append(dst, '{')
		for i, key := range slices.Sorted(maps.Keys(v)) {
			if i != 0 {
				dst = append(dst, ',', ' ')
			}
			dst = appendString(dst, key, 0)
			dst = append(dst, ':', ' ')
			var err error
			dst, err = appendYAML(dst, v[key], 0)
			if err != nil {
				return nil, err
			}
		}
		return append(dst, '}'), nil
	default:
		return nil, intact.ErrUnsupported
	}
}

func appendFloat(dst []byte, v float64) []byte {
	switch {
	case math.IsNaN(v):
		return append(dst, ".nan"...)
	case math.IsInf(v, 1):
		return append(dst, ".inf"...)
	case math.IsInf(v, -1):
		return append(dst, "-.inf"...)
	}
	start := len(dst)
	dst = strconv.AppendFloat(dst, v, 'g', -1, 64)
	if bytes.IndexByte(dst[start:], '.') >= 0 {
		return dst
	}
	// YAML 1.1 reads a number without a dot as an integer or a string.
	if e := bytes.IndexByte(dst[start:], 'e'); e >= 0 {
		return slices.Insert(dst, start+e, '.', '0')
	}
	return append(dst, '.', '0')
}

func appendTimestamp(dst []byte, t time.Time, style byte) []byte {
	if style != '\'' && style != '"' {
		return t.AppendFormat(dst, time.RFC3339Nano)
	}
	dst = t.AppendFormat(append(dst, style), time.RFC3339Nano)
	return append(dst, style)
}

func appendString(dst []byte, text string, style byte) []byte {
	if style == 0 {
		// An overflowing numeric literal needs quotes just as much as a valid one.
		if kind, _, err := resolvePlain(text, false); err != nil || kind != intact.String || yaml11Typed(text) {
			style = '"'
		}
	}
	return appendTaggedString(dst, text, style)
}

// yaml11Typed reports whether a YAML 1.1 reader can resolve the plain
// scalar s to a type other than a string. The check is conservative.
func yaml11Typed(s string) bool {
	switch s {
	case "y", "Y", "yes", "Yes", "YES", "n", "N", "no", "No", "NO",
		"on", "On", "ON", "off", "Off", "OFF", "=":
		return true
	}
	if _, ok := scanTimestamp(s); ok {
		return true
	}
	body := strings.TrimPrefix(strings.TrimPrefix(s, "+"), "-")
	if body == "" || body[0] != '.' && !isDecimal(body[0]) {
		return false
	}
	// Integers in all bases, sexagesimal numbers and floats.
	return strings.Trim(body, "0123456789abcdefABCDEF_.:xXoO+-") == ""
}

// With an explicit string tag, only syntax constrains the scalar style.
func appendTaggedString(dst []byte, text string, style byte) []byte {
	if style == '"' || strings.ContainsFunc(text, needsEscape) {
		return strconv.AppendQuote(dst, text)
	}
	if style == '\'' {
		dst = append(dst, '\'')
		for {
			part, rest, more := strings.Cut(text, "'")
			dst = append(dst, part...)
			if !more {
				return append(dst, '\'')
			}
			dst = append(dst, '\'', '\'')
			text = rest
		}
	}
	if plainSyntax(text) {
		return append(dst, text...)
	}
	return strconv.AppendQuote(dst, text)
}

// Even quoted line breaks are folded unless escaped in a double-quoted scalar.
func needsEscape(r rune) bool {
	switch r {
	case '\u2028', '\u2029', '\ufeff', '\ufffe', '\uffff':
		return true
	}
	return r < ' ' && r != '\t' || r >= 0x7f && r <= 0x9f
}

// Use the same safe subset for block keys, flow keys and values.
func plainSyntax(s string) bool {
	if s == "" || s == "<<" || strings.ContainsAny(s, "[]{},\t") {
		return false
	}
	if strings.ContainsRune(" #&*!|>'\"%@`?:", rune(s[0])) || strings.HasSuffix(s, " ") {
		return false
	}
	if s == "-" || strings.HasPrefix(s, "- ") || strings.HasPrefix(s, "---") || strings.HasPrefix(s, "...") {
		return false
	}
	return !strings.HasSuffix(s, ":") && !strings.Contains(s, ": ") && !strings.Contains(s, " #")
}

// appendBlockYAML starts immediately after a mapping colon or sequence dash.
// The caller owns the final line ending, including its possible absence.
// Each nested level adds step spaces to indent.
func appendBlockYAML(dst []byte, value any, indent, eol []byte, step int) ([]byte, error) {
	layout := blockLayout{indent: indent, eol: eol, step: step}
	return layout.appendValue(dst, value, 0)
}

type blockLayout struct {
	indent, eol []byte
	step        int
}

func (l blockLayout) line(dst []byte, depth int) []byte {
	dst = append(dst, l.eol...)
	dst = append(dst, l.indent...)
	for range depth * l.step {
		dst = append(dst, ' ')
	}
	return dst
}

func (l blockLayout) appendValue(dst []byte, value any, depth int) ([]byte, error) {
	switch v := value.(type) {
	case []any:
		if len(v) == 0 {
			break
		}
		for _, child := range v {
			dst = append(l.line(dst, depth), '-')
			var err error
			dst, err = l.appendValue(dst, child, depth+1)
			if err != nil {
				return nil, err
			}
		}
		return dst, nil
	case map[string]any:
		if len(v) == 0 {
			break
		}
		for _, key := range slices.Sorted(maps.Keys(v)) {
			dst = appendString(l.line(dst, depth), key, 0)
			dst = append(dst, ':')
			var err error
			dst, err = l.appendValue(dst, v[key], depth+1)
			if err != nil {
				return nil, err
			}
		}
		return dst, nil
	}
	return appendYAML(append(dst, ' '), value, 0)
}
