package yaml

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/yaml/internal/parser"
)

const yamlTag = "tag:yaml.org,2002:"

func scalarValue(e *parser.Event) (intact.Kind, any, error) {
	text, tag := string(e.Value), string(e.Tag)
	if tag == "!" || tag == yamlTag+"str" || tag == "" && e.Style != parser.Style(parser.PLAIN_SCALAR_STYLE) {
		return intact.String, text, nil
	}
	if tag == yamlTag+"timestamp" {
		v, err := parseTimestamp(text)
		if err != nil {
			return intact.Missing, nil, fmt.Errorf("%w: %w", intact.ErrUnsupported, err)
		}
		return intact.DateTime, v, nil
	}
	kind, value, err := resolvePlain(text, tag == yamlTag+"float")
	if err != nil {
		return intact.Missing, nil, err
	}
	if tag == "" || tag == yamlTag+"null" && kind == intact.Null || tag == yamlTag+"bool" && kind == intact.Bool ||
		tag == yamlTag+"int" && kind == intact.Integer || tag == yamlTag+"float" && kind == intact.Float {
		return kind, value, nil
	}
	return intact.Missing, nil, fmt.Errorf("%w: invalid scalar for tag %q", intact.ErrUnsupported, tag)
}

func resolvePlain(text string, forceFloat bool) (intact.Kind, any, error) {
	switch text {
	case "", "~", "null", "Null", "NULL":
		return intact.Null, nil, nil
	case "true", "True", "TRUE":
		return intact.Bool, true, nil
	case "false", "False", "FALSE":
		return intact.Bool, false, nil
	case ".inf", ".Inf", ".INF", "+.inf", "+.Inf", "+.INF":
		return intact.Float, math.Inf(1), nil
	case "-.inf", "-.Inf", "-.INF":
		return intact.Float, math.Inf(-1), nil
	case ".nan", ".NaN", ".NAN":
		return intact.Float, math.NaN(), nil
	}
	if !forceFloat && isInteger(text) {
		base := 10
		if strings.HasPrefix(text, "0x") || strings.HasPrefix(text, "0o") {
			base = 0
		}
		n, err := strconv.ParseInt(text, base, 64)
		if err != nil {
			return intact.Missing, nil, fmt.Errorf("%w: integer outside int64", intact.ErrUnsupported)
		}
		return intact.Integer, n, nil
	}
	if isFloat(text) {
		v, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return intact.Missing, nil, fmt.Errorf("%w: number outside float64", intact.ErrUnsupported)
		}
		return intact.Float, v, nil
	}
	return intact.String, text, nil
}

func isDecimal(b byte) bool { return b >= '0' && b <= '9' }

func isOctal(b byte) bool { return b >= '0' && b <= '7' }

func isHex(b byte) bool { return isDecimal(b) || b|0x20 >= 'a' && b|0x20 <= 'f' }

// countPrefix counts the leading bytes of s that match.
func countPrefix(s string, match func(byte) bool) int {
	n := 0
	for n < len(s) && match(s[n]) {
		n++
	}
	return n
}

func trimSign(s string) string {
	if s != "" && (s[0] == '+' || s[0] == '-') {
		return s[1:]
	}
	return s
}

// isInteger matches the YAML 1.2 core schema: [-+]?[0-9]+, 0o[0-7]+ or 0x[0-9a-fA-F]+.
func isInteger(s string) bool {
	if len(s) > 2 && s[0] == '0' && (s[1] == 'o' || s[1] == 'x') {
		match := isHex
		if s[1] == 'o' {
			match = isOctal
		}
		return countPrefix(s[2:], match) == len(s)-2
	}
	s = trimSign(s)
	return s != "" && countPrefix(s, isDecimal) == len(s)
}

// isFloat matches the YAML 1.2 core schema:
// [-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?.
func isFloat(s string) bool {
	s = trimSign(s)
	whole := countPrefix(s, isDecimal)
	s = s[whole:]
	if s != "" && s[0] == '.' {
		fraction := countPrefix(s[1:], isDecimal)
		if whole == 0 && fraction == 0 {
			return false
		}
		s = s[1+fraction:]
	} else if whole == 0 {
		return false
	}
	if s == "" {
		return true
	}
	if s[0] != 'e' && s[0] != 'E' {
		return false
	}
	s = trimSign(s[1:])
	return s != "" && countPrefix(s, isDecimal) == len(s)
}

func parseTimestamp(text string) (time.Time, error) {
	stamp, ok := scanTimestamp(text)
	if !ok {
		return time.Time{}, errors.New("invalid timestamp")
	}
	zone := time.UTC
	if stamp.hours > 23 || stamp.minutes > 59 {
		return time.Time{}, errors.New("invalid timestamp offset")
	}
	if offset := stamp.offset(); offset != 0 {
		zone = time.FixedZone("", offset)
	}
	layout, value := "2006-1-2", stamp.date
	if stamp.clock != "" {
		clock, fraction, _ := strings.Cut(stamp.clock, ".")
		fraction = strings.TrimRight(fraction, "0")
		if len(fraction) > 9 {
			return time.Time{}, fmt.Errorf("%w: sub-nanosecond timestamp", intact.ErrUnsupported)
		}
		if fraction != "" {
			clock += "." + fraction
		}
		layout += " 15:04:05"
		value += " " + clock
	}
	v, err := time.ParseInLocation(layout, value, zone)
	if err != nil {
		return time.Time{}, errors.New("timestamp out of range")
	}
	return v, nil
}
