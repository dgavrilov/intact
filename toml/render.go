package toml

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/pelletier/go-toml/v2"
)

func quote(s string, style byte) []byte {
	if style == '\'' && !strings.ContainsRune(s, '\'') {
		literal := true
		for _, r := range s {
			if r < ' ' && r != '\t' || r == 0x7f {
				literal = false
				break
			}
		}
		if literal {
			return []byte("'" + s + "'")
		}
	}
	// JSON string escapes are also valid in TOML basic strings, except that
	// TOML additionally requires DEL to be escaped.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	b := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	if bytes.IndexByte(b, 0x7f) >= 0 {
		b = bytes.ReplaceAll(b, []byte{0x7f}, []byte(`\u007f`))
	}
	return b
}

func keyText(key string, style byte) []byte {
	if style != '\'' && style != '"' && key != "" &&
		strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") == "" {
		return []byte(key)
	}
	return quote(key, style)
}

// Only the changed value is serialized. Objects in value position must stay
// inline: emitting a header there would change the scope of subsequent keys.
func render(dst []byte, v any, style byte) ([]byte, error) {
	switch x := v.(type) {
	case string:
		return append(dst, quote(x, style)...), nil
	case int64:
		return strconv.AppendInt(dst, x, 10), nil
	case bool:
		return strconv.AppendBool(dst, x), nil
	case float64:
		return renderFloat(dst, x), nil
	case time.Time:
		return renderTime(dst, x)
	case toml.LocalDate:
		return renderLocalDate(dst, x)
	case toml.LocalTime:
		return renderLocalTime(dst, x)
	case toml.LocalDateTime:
		b, err := renderLocalDate(dst, x.LocalDate)
		if err != nil {
			return nil, err
		}
		return renderLocalTime(append(b, 'T'), x.LocalTime)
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

func renderLocalDate(dst []byte, x toml.LocalDate) ([]byte, error) {
	if x.Year < 0 || x.Year > 9999 || x.Month < 1 || x.Month > 12 || x.Day < 1 ||
		x.Day > time.Date(x.Year, time.Month(x.Month)+1, 0, 0, 0, 0, 0, time.UTC).Day() {
		return nil, intact.ErrOutOfRange
	}
	return append(dst, x.String()...), nil
}

// Normalize gives local times the precision a reparse reports. Precision 0
// selects the fewest digits that keep the nanoseconds. A smaller precision
// that drops nonzero digits is out of range.
func (backend) Normalize(v any) (any, error) {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, elem := range x {
			n, err := backend{}.Normalize(elem)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, elem := range x {
			n, err := backend{}.Normalize(elem)
			if err != nil {
				return nil, err
			}
			out[k] = n
		}
		return out, nil
	case toml.LocalTime:
		return normalizeClock(x)
	case toml.LocalDateTime:
		clock, err := normalizeClock(x.LocalTime)
		x.LocalTime = clock
		return x, err
	}
	return v, nil
}

func normalizeClock(x toml.LocalTime) (toml.LocalTime, error) {
	if x.Nanosecond <= 0 || x.Nanosecond > 999999999 || x.Precision < 0 || x.Precision > 9 {
		return x, nil
	}
	digits := 9
	for n := x.Nanosecond; n%10 == 0; n /= 10 {
		digits--
	}
	if x.Precision == 0 {
		x.Precision = digits
	} else if x.Precision < digits {
		return x, fmt.Errorf("%w: precision %d drops nanoseconds", intact.ErrOutOfRange, x.Precision)
	}
	return x, nil
}

func renderLocalTime(dst []byte, x toml.LocalTime) ([]byte, error) {
	if x.Precision < 0 || x.Precision > 9 || x.Hour < 0 || x.Hour > 23 || x.Minute < 0 || x.Minute > 59 ||
		x.Second < 0 || x.Second > 59 || x.Nanosecond < 0 || x.Nanosecond > 999999999 {
		return nil, intact.ErrOutOfRange
	}
	return append(dst, x.String()...), nil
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
