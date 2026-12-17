package yaml

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/yaml/internal/parser"
)

const yamlTag = "tag:yaml.org,2002:"

var (
	integerLiteral = regexp.MustCompile(`^([+-]?[0-9]+|0o[0-7]+|0x[0-9a-fA-F]+)$`)
	floatLiteral   = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?$`)
)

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
	return intact.Missing, nil, fmt.Errorf("%w: invalid YAML scalar for tag %q", intact.ErrUnsupported, tag)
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
	if !forceFloat && integerLiteral.MatchString(text) {
		base := 10
		if strings.HasPrefix(text, "0x") || strings.HasPrefix(text, "0o") {
			base = 0
		}
		n, err := strconv.ParseInt(text, base, 64)
		if err != nil {
			return intact.Missing, nil, fmt.Errorf("%w: YAML integer outside int64", intact.ErrUnsupported)
		}
		return intact.Integer, n, nil
	}
	if floatLiteral.MatchString(text) {
		v, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return intact.Missing, nil, fmt.Errorf("%w: YAML number outside float64", intact.ErrUnsupported)
		}
		return intact.Float, v, nil
	}
	return intact.String, text, nil
}

func parseTimestamp(text string) (time.Time, error) {
	parts := timestampPattern.FindStringSubmatch(text)
	if parts == nil {
		return time.Time{}, fmt.Errorf("invalid YAML timestamp %q", text)
	}
	zone := time.UTC
	if parts[1] != "" {
		hours, _ := strconv.Atoi(parts[2])
		minutes, _ := strconv.Atoi(parts[3])
		if hours > 23 || minutes > 59 {
			return time.Time{}, fmt.Errorf("invalid timestamp offset in %q", text)
		}
		offset := (hours*60 + minutes) * 60
		if parts[1] == "-" {
			offset = -offset
		}
		if offset != 0 {
			zone = time.FixedZone("", offset)
		}
		text = text[:strings.LastIndex(text, parts[1])]
	}
	fields := strings.FieldsFunc(strings.TrimSuffix(text, "Z"), func(r rune) bool {
		return r == 'T' || r == 't' || r == ' ' || r == '\t'
	})
	layout, value := "2006-1-2", fields[0]
	if len(fields) == 2 {
		clock, fraction, _ := strings.Cut(fields[1], ".")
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
		return time.Time{}, fmt.Errorf("YAML timestamp: %w", err)
	}
	return v, nil
}
