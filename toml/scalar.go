// Adapted from github.com/pelletier/go-toml/v2 v2.4.3 (decode.go), MIT license.

package toml

import (
	"math"
	"strconv"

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
			return nil, parser.NewParserError(b, "integer outside int64")
		}
		return v, nil
	case parser.Float:
		switch string(b) {
		case "nan", "+nan", "-nan":
			return math.NaN(), nil
		}
		// The scanner has checked the syntax, so only the range can fail.
		v, err := strconv.ParseFloat(string(b), 64)
		if err != nil {
			return nil, parser.NewParserError(b, "number outside float64")
		}
		return v, nil
	case parser.LocalDate:
		return parseLocalDate(b)
	case parser.LocalTime:
		return parseLocalTimeText(b)
	case parser.LocalDateTime:
		return parseLocalDateTimeText(b)
	case parser.DateTime:
		return parseDateTime(b)
	default:
		return nil, parser.NewParserError(b, "expected a scalar value")
	}
}
