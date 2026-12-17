package jsonc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc/internal/parser"
)

// Preserve the distinction between an integer and a whole-valued float, even
// inside a replacement container. encoding/json drops the decimal in 1.0.
func appendValue(dst []byte, value any) ([]byte, error) {
	switch x := value.(type) {
	case nil:
		return append(dst, "null"...), nil
	case string:
		return append(dst, parser.String(x)...), nil
	case bool:
		return strconv.AppendBool(dst, x), nil
	case json.Number:
		return appendNumber(dst, x)
	case int64:
		return strconv.AppendInt(dst, x, 10), nil
	case float64:
		return appendFloat(dst, x)
	case []any:
		return appendArray(dst, x)
	case map[string]any:
		return appendObject(dst, x)
	default:
		return nil, fmt.Errorf("%w: JSON value %T", intact.ErrUnsupported, value)
	}
}

func appendNumber(dst []byte, x json.Number) ([]byte, error) {
	token, err := json.Marshal(x)
	if err != nil || len(x) == 0 {
		return nil, intact.ErrTypeMismatch
	}
	return append(dst, token...), nil
}

func appendFloat(dst []byte, x float64) ([]byte, error) {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil, fmt.Errorf("%w: JSON cannot encode %v", intact.ErrUnsupported, x)
	}
	start := len(dst)
	dst = strconv.AppendFloat(dst, x, 'g', -1, 64)
	if !bytes.ContainsAny(dst[start:], ".eE") {
		dst = append(dst, '.', '0')
	}
	return dst, nil
}

func appendArray(dst []byte, x []any) ([]byte, error) {
	dst = append(dst, '[')
	for i, v := range x {
		if i > 0 {
			dst = append(dst, ',')
		}
		var err error
		if dst, err = appendValue(dst, v); err != nil {
			return nil, err
		}
	}
	return append(dst, ']'), nil
}

// appendObject sorts keys for deterministic output.
func appendObject(dst []byte, x map[string]any) ([]byte, error) {
	dst = append(dst, '{')
	for i, k := range slices.Sorted(maps.Keys(x)) {
		if i > 0 {
			dst = append(dst, ',')
		}
		dst = append(append(dst, parser.String(k)...), ':')
		var err error
		if dst, err = appendValue(dst, x[k]); err != nil {
			return nil, err
		}
	}
	return append(dst, '}'), nil
}
