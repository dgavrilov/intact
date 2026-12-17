// Adapted from github.com/pelletier/go-toml/v2 v2.4.3 (decode.go), MIT license.

package toml

import (
	"math"
	"strconv"
	"time"

	"github.com/dgavrilov/intact/toml/internal/parser"
)

func scalar(expr *parser.Node) (any, error) {
	b := expr.Data
	switch expr.Kind {
	case parser.String:
		return string(b), nil
	case parser.Bool:
		return string(b) == "true", nil
	case parser.Integer:
		// The scanner has checked prefixes, separators and leading zeros.
		v, err := strconv.ParseInt(string(b), 0, 64)
		if err != nil {
			return nil, parser.NewParserError(b, "invalid integer: %s", err)
		}
		return v, nil
	case parser.Float:
		switch string(b) {
		case "nan", "+nan", "-nan":
			return math.NaN(), nil
		}
		v, err := strconv.ParseFloat(string(b), 64)
		if err != nil {
			return nil, parser.NewParserError(b, "invalid float: %s", err)
		}
		return v, nil
	case parser.LocalDate:
		return parseLocalDate(b)
	case parser.LocalTime:
		var v LocalTime
		err := v.UnmarshalText(b)
		return v, err
	case parser.LocalDateTime:
		var v LocalDateTime
		err := v.UnmarshalText(b)
		return v, err
	case parser.DateTime:
		return parseDateTime(b)
	default:
		return nil, parser.NewParserError(b, "expected a scalar value")
	}
}

func isDecimalDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

// parseLocalDate parses a date of the exact form YYYY-MM-DD and validates
// its components.
func parseLocalDate(b []byte) (LocalDate, error) {
	var date LocalDate

	if len(b) != 10 || b[4] != '-' || b[7] != '-' {
		return date, parser.NewParserError(b, "dates are expected to have the format YYYY-MM-DD")
	}

	var err error
	date.Year, err = parseDecimalDigits(b[0:4])
	if err != nil {
		return date, err
	}
	date.Month, err = parseDecimalDigits(b[5:7])
	if err != nil {
		return date, err
	}
	date.Day, err = parseDecimalDigits(b[8:10])
	if err != nil {
		return date, err
	}

	if date.Month < 1 || date.Month > 12 {
		return date, parser.NewParserError(b[5:7], "impossible date")
	}
	maxDay := daysIn(date.Month, date.Year)
	if date.Day < 1 || date.Day > maxDay {
		return date, parser.NewParserError(b[8:10], "impossible date")
	}

	return date, nil
}

func daysIn(month int, year int) int {
	switch month {
	case 2:
		if isLeapYear(year) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	default:
		return 31
	}
}

func isLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

// parseDecimalDigits parses a sequence of digits as a decimal number.
func parseDecimalDigits(b []byte) (int, error) {
	v := 0
	for i, c := range b {
		if !isDecimalDigit(c) {
			return 0, parser.NewParserError(b[i:i+1], "expected digit (0-9)")
		}
		v = v*10 + int(c-'0')
	}
	return v, nil
}

// parseLocalTime parses a time of the form HH:MM with optional seconds and an
// optional fractional part (TOML v1.1.0). It returns the remaining bytes after
// the time.
func parseLocalTime(b []byte) (LocalTime, []byte, error) {
	var t LocalTime

	// check if b matches to have expected format HH:MM[:SS[.NNNNNN]]
	const localTimeByteMinLen = 5
	if len(b) < localTimeByteMinLen {
		return t, nil, parser.NewParserError(b, "times are expected to have the format HH:MM[:SS[.NNNNNN]]")
	}

	var err error
	t.Hour, err = parseDecimalDigits(b[0:2])
	if err != nil {
		return t, nil, err
	}
	if t.Hour > 23 {
		return t, nil, parser.NewParserError(b[0:2], "hour cannot be greater than 23")
	}
	if b[2] != ':' {
		return t, nil, parser.NewParserError(b[2:3], "expecting colon between hours and minutes")
	}

	t.Minute, err = parseDecimalDigits(b[3:5])
	if err != nil {
		return t, nil, err
	}
	if t.Minute > 59 {
		return t, nil, parser.NewParserError(b[3:5], "minutes cannot be greater than 59")
	}

	b = b[5:]

	// TOML 1.1 allows HH:MM, but fractions require seconds.
	if len(b) == 0 || b[0] != ':' {
		return t, b, nil
	}
	if len(b) < 3 {
		return t, nil, parser.NewParserError(b, "incomplete seconds")
	}
	t.Second, err = parseDecimalDigits(b[1:3])
	if err != nil {
		return t, nil, err
	}
	if t.Second > 59 {
		return t, nil, parser.NewParserError(b[1:3], "seconds cannot be greater than 59")
	}
	b = b[3:]
	if len(b) == 0 || b[0] != '.' {
		return t, b, nil
	}
	if len(b) == 1 || !isDecimalDigit(b[1]) {
		return t, nil, parser.NewParserError(b[:1], "expected digits after decimal point")
	}
	b = b[1:]
	scale := 100_000_000
	for len(b) > 0 && isDecimalDigit(b[0]) {
		if scale > 0 {
			t.Nanosecond += int(b[0]-'0') * scale
			t.Precision++
			scale /= 10
		}
		b = b[1:]
	}
	return t, b, nil
}

// parseLocalDateTime parses a local date time of the form
// YYYY-MM-DD(T|t| )HH:MM[:SS[.NNNNNNNNN]]. It returns the remaining bytes after the
// date-time.
func parseLocalDateTime(b []byte) (LocalDateTime, []byte, error) {
	var dt LocalDateTime

	const localDateTimeByteMinLen = 11
	if len(b) < localDateTimeByteMinLen {
		return dt, nil, parser.NewParserError(b, "local datetimes are expected to have the format YYYY-MM-DDTHH:MM[:SS[.NNNNNNNNN]]")
	}

	date, err := parseLocalDate(b[:10])
	if err != nil {
		return dt, nil, err
	}
	dt.LocalDate = date

	sep := b[10]
	if sep != 'T' && sep != ' ' && sep != 't' {
		return dt, nil, parser.NewParserError(b[10:11], "datetime separator is expected to be T or a space")
	}

	t, rest, err := parseLocalTime(b[11:])
	if err != nil {
		return dt, nil, err
	}
	dt.LocalTime = t

	return dt, rest, nil
}

// parseDateTime parses a date-time with a timezone offset (Z or +/-HH:MM).
func parseDateTime(b []byte) (time.Time, error) {
	dt, b, err := parseLocalDateTime(b)
	if err != nil {
		return time.Time{}, err
	}

	if len(b) == 1 && (b[0] == 'Z' || b[0] == 'z') {
		return dt.AsTime(time.UTC), nil
	}
	if len(b) != 6 || (b[0] != '+' && b[0] != '-') || b[3] != ':' {
		return time.Time{}, parser.NewParserError(b, "invalid date-time timezone")
	}
	hours, err := parseDecimalDigits(b[1:3])
	if err != nil {
		return time.Time{}, err
	}
	minutes, err := parseDecimalDigits(b[4:6])
	if err != nil {
		return time.Time{}, err
	}
	if hours > 23 || minutes > 59 {
		return time.Time{}, parser.NewParserError(b, "invalid timezone offset")
	}
	seconds := hours*3600 + minutes*60
	if seconds == 0 {
		return dt.AsTime(time.UTC), nil
	}
	if b[0] == '-' {
		seconds = -seconds
	}
	return dt.AsTime(time.FixedZone("", seconds)), nil
}
