package toml

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dgavrilov/intact"
)

func appendQuoted(dst []byte, s string, style byte) []byte {
	if style == '\'' && literalSafe(s) {
		dst = append(dst, '\'')
		dst = append(dst, s...)
		return append(dst, '\'')
	}
	return appendBasic(dst, s)
}

// literalSafe reports whether a literal string can hold s: a literal string
// has no escapes, so it cannot hold its quote or control characters except tab.
func literalSafe(s string) bool {
	for i := range len(s) {
		if b := s[i]; b == '\'' || b < ' ' && b != '\t' || b == 0x7f {
			return false
		}
	}
	return true
}

// appendBasic writes a basic string. It uses the escapes of encoding/json and
// also escapes DEL, as TOML requires.
func appendBasic(dst []byte, s string) []byte {
	dst = append(dst, '"')
	for i := 0; i < len(s); i++ {
		b := s[i]
		switch {
		case b == '"' || b == '\\' || b < ' ' || b == 0x7f:
			dst = appendEscape(dst, b)
		case b == 0xe2 && i+2 < len(s) && s[i+1] == 0x80 && s[i+2]&^1 == 0xa8:
			// U+2028 and U+2029, as encoding/json writes them.
			dst = append(dst, '\\', 'u', '2', '0', '2', hexDigits[s[i+2]&1+8])
			i += 2
		default:
			dst = append(dst, b)
		}
	}
	return append(dst, '"')
}

const hexDigits = "0123456789abcdef"

// appendEscape writes the escape of a quote, a backslash or a control character.
func appendEscape(dst []byte, b byte) []byte {
	switch b {
	case '"', '\\':
		return append(dst, '\\', b)
	case '\b':
		return append(dst, `\b`...)
	case '\f':
		return append(dst, `\f`...)
	case '\n':
		return append(dst, `\n`...)
	case '\r':
		return append(dst, `\r`...)
	case '\t':
		return append(dst, `\t`...)
	}
	return append(dst, '\\', 'u', '0', '0', hexDigits[b>>4], hexDigits[b&0xf])
}

// renderLike writes v in the style of the old value text where that style can
// hold v: a multi-line string, an integer base, or the separator of a date-time.
// The line break nl follows the opening delimiter of a multi-line string.
func renderLike(old []byte, v any, nl string) ([]byte, error) {
	switch x := v.(type) {
	case string:
		if bytes.HasPrefix(old, []byte(`"""`)) || bytes.HasPrefix(old, []byte(`'''`)) {
			return appendMultiline(nil, old, x, nl), nil
		}
	case int64:
		if len(old) > 2 && old[0] == '0' && x >= 0 {
			if out, ok := appendBase(nil, old, x); ok {
				return out, nil
			}
		}
	}
	out, err := render(nil, v, old[0])
	if err != nil {
		return nil, err
	}
	switch v.(type) {
	case time.Time, LocalDateTime:
		// A date-time has the date in its first 10 bytes.
		if len(old) > 10 && old[4] == '-' && isDecimalDigit(old[0]) && (old[10] == ' ' || old[10] == 't') {
			out[10] = old[10]
		}
	}
	return out, nil
}

// appendBase writes x with the prefix of old and the case of its hexadecimal
// digits. Separators are not kept. It reports false for a decimal old value.
func appendBase(dst, old []byte, x int64) ([]byte, bool) {
	var base int
	switch old[1] {
	case 'x':
		base = 16
	case 'o':
		base = 8
	case 'b':
		base = 2
	default:
		return nil, false
	}
	dst = append(dst, old[:2]...)
	start := len(dst)
	dst = strconv.AppendInt(dst, x, base)
	if bytes.ContainsAny(old[2:], "ABCDEF") {
		copy(dst[start:], bytes.ToUpper(dst[start:]))
	}
	return dst, true
}

// appendMultiline writes v as a multi-line string with the delimiter of old.
// A literal string that cannot hold v becomes a basic one. The line breaks of v
// are written as they are. A line break after the opening delimiter is not
// part of the value: it is kept from old and added before a leading line break.
func appendMultiline(dst, old []byte, v, nl string) []byte {
	delim := `"""`
	if old[0] == '\'' && multilineLiteralSafe(v) {
		delim = `'''`
	}
	dst = append(dst, delim...)
	if old[3] == '\r' || old[3] == '\n' || strings.HasPrefix(v, "\n") || strings.HasPrefix(v, "\r\n") {
		dst = append(dst, nl...)
	}
	if delim == `'''` {
		dst = append(dst, v...)
	} else {
		dst = appendMultilineBasic(dst, v)
	}
	return append(dst, delim...)
}

// multilineLiteralSafe reports whether a multi-line literal string can hold v.
// A quote at the end would join the closing delimiter.
func multilineLiteralSafe(v string) bool {
	if strings.Contains(v, "'''") || strings.HasSuffix(v, "'") {
		return false
	}
	for i := range len(v) {
		b := v[i]
		if b == '\r' && (i+1 == len(v) || v[i+1] != '\n') || b < ' ' && b != '\t' && b != '\n' && b != '\r' || b == 0x7f {
			return false
		}
	}
	return true
}

// appendMultilineBasic escapes backslashes, control characters except line
// breaks and tab, and each quote that another quote or the closing delimiter follows.
func appendMultilineBasic(dst []byte, v string) []byte {
	for i := range len(v) {
		b := v[i]
		switch {
		case b == '"' && (i+1 == len(v) || v[i+1] == '"'):
			dst = append(dst, '\\', '"')
		case b == '\n' || b == '\t' || b == '\r' && i+1 < len(v) && v[i+1] == '\n':
			dst = append(dst, b)
		case b == '\\' || b < ' ' || b == 0x7f:
			dst = appendEscape(dst, b)
		default:
			dst = append(dst, b)
		}
	}
	return dst
}

func keyText(key string, style byte) []byte {
	if style != '\'' && style != '"' && key != "" &&
		strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") == "" {
		return []byte(key)
	}
	return appendQuoted(nil, key, style)
}

// Only the changed value is serialized. Objects in value position must stay
// inline: emitting a header there would change the scope of subsequent keys.
func render(dst []byte, v any, style byte) ([]byte, error) {
	switch x := v.(type) {
	case string:
		return appendQuoted(dst, x, style), nil
	case int64:
		return strconv.AppendInt(dst, x, 10), nil
	case bool:
		return strconv.AppendBool(dst, x), nil
	case float64:
		return renderFloat(dst, x), nil
	case time.Time:
		return renderTime(dst, x)
	case LocalDate:
		return renderLocalDate(dst, x)
	case LocalTime:
		return renderLocalTime(dst, x)
	case LocalDateTime:
		return renderLocalDateTime(dst, x)
	case []any:
		return renderArray(dst, x)
	case map[string]any:
		b, err := fields(append(dst, '{'), x, ", ")
		if err != nil {
			return nil, err
		}
		return append(b, '}'), nil
	default:
		return nil, intact.ErrUnsupported
	}
}

func renderFloat(dst []byte, x float64) []byte {
	switch {
	case math.IsNaN(x):
		return append(dst, "nan"...)
	case math.IsInf(x, 1):
		return append(dst, "inf"...)
	case math.IsInf(x, -1):
		return append(dst, "-inf"...)
	}
	start := len(dst)
	dst = strconv.AppendFloat(dst, x, 'g', -1, 64)
	if !bytes.ContainsAny(dst[start:], ".e") {
		dst = append(dst, '.', '0')
	}
	return dst
}

func renderTime(dst []byte, x time.Time) ([]byte, error) {
	_, offset := x.Zone()
	if offset%60 != 0 {
		return nil, intact.ErrUnsupported
	}
	b, err := x.AppendText(dst)
	if err != nil {
		return nil, intact.ErrOutOfRange
	}
	return b, nil
}

func renderLocalDate(dst []byte, x LocalDate) ([]byte, error) {
	if x.Year < 0 || x.Year > 9999 || x.Month < 1 || x.Month > 12 || x.Day < 1 || x.Day > daysIn(x.Month, x.Year) {
		return nil, intact.ErrOutOfRange
	}
	return append(dst, x.String()...), nil
}

// Normalize gives local times the precision a reparse reports. The core
// already copied the caller's containers, so normalize their values in place.
func (backend) Normalize(v any) (any, error) {
	return normalizePrecision(v), nil
}

func normalizePrecision(v any) any {
	switch x := v.(type) {
	case []any:
		for i, elem := range x {
			x[i] = normalizePrecision(elem)
		}
	case map[string]any:
		for k, elem := range x {
			x[k] = normalizePrecision(elem)
		}
	case LocalTime:
		if x.Precision == 0 && x.Nanosecond > 0 {
			x.Precision = fractionalDigits(x.Nanosecond)
			return x
		}
	case LocalDateTime:
		if x.Precision == 0 && x.Nanosecond > 0 {
			x.Precision = fractionalDigits(x.Nanosecond)
			return x
		}
	}
	return v
}

func fractionalDigits(ns int) int {
	digits := 9
	for ns > 0 && ns%10 == 0 {
		digits--
		ns /= 10
	}
	return digits
}

func renderLocalTime(dst []byte, x LocalTime) ([]byte, error) {
	if x.Precision < 0 || x.Precision > 9 || x.Hour < 0 || x.Hour > 23 || x.Minute < 0 || x.Minute > 59 ||
		x.Second < 0 || x.Second > 59 || x.Nanosecond < 0 || x.Nanosecond > 999999999 {
		return nil, intact.ErrOutOfRange
	}
	if x.Precision > 0 && x.Nanosecond > 0 && x.Precision < fractionalDigits(x.Nanosecond) {
		return nil, fmt.Errorf("%w: precision %d drops nanoseconds", intact.ErrOutOfRange, x.Precision)
	}
	return append(dst, x.String()...), nil
}

func renderLocalDateTime(dst []byte, x LocalDateTime) ([]byte, error) {
	b, err := renderLocalDate(dst, x.LocalDate)
	if err != nil {
		return nil, err
	}
	return renderLocalTime(append(b, 'T'), x.LocalTime)
}

func renderArray(dst []byte, values []any) ([]byte, error) {
	dst = append(dst, '[')
	for i, elem := range values {
		if i > 0 {
			dst = append(dst, ',', ' ')
		}
		var err error
		dst, err = render(dst, elem, 0)
		if err != nil {
			return nil, err
		}
	}
	return append(dst, ']'), nil
}

func fields(dst []byte, values map[string]any, sep string) ([]byte, error) {
	for i, k := range slices.Sorted(maps.Keys(values)) {
		if i > 0 {
			dst = append(dst, sep...)
		}
		dst = append(dst, keyText(k, 0)...)
		dst = append(dst, " = "...)
		var err error
		dst, err = render(dst, values[k], 0)
		if err != nil {
			return nil, err
		}
	}
	return dst, nil
}
