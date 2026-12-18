package core

import (
	"encoding/json"
	"math"
	"reflect"
	"time"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
)

func equalValue(x *Item, v any) bool {
	switch x.Kind {
	case intact.Object:
		m, ok := v.(map[string]any)
		if !ok || len(m) != len(x.Keys) {
			return false
		}
		for i, key := range x.Keys {
			child, found := m[key]
			if !found || !equalValue(x.Children[i], child) {
				return false
			}
		}
		return true
	case intact.Array:
		a, ok := v.([]any)
		if !ok || len(a) != len(x.Children) {
			return false
		}
		for i, elem := range a {
			if !equalValue(x.Children[i], elem) {
				return false
			}
		}
		return true
	default:
		return sameScalar(x.Scalar, v)
	}
}

func sameScalar(a, b any) bool {
	switch x := a.(type) {
	case float64:
		y, ok := b.(float64)
		// TOML permits signed NaNs. Preserve their original spelling on a no-op,
		// but treat a sign change on zero as an explicit edit.
		return ok && (math.Float64bits(x) == math.Float64bits(y) || math.IsNaN(x) && math.IsNaN(y))
	case time.Time:
		y, ok := b.(time.Time)
		return ok && x.Equal(y) && offset(x) == offset(y)
	default:
		return reflect.DeepEqual(a, b)
	}
}

func offset(t time.Time) int {
	_, seconds := t.Zone()
	return seconds
}

// Limit recursive input from user-owned containers, including cyclic slices and maps.
func normalize(v any, depth int) (any, error) {
	if depth > MaxDepth {
		return nil, intact.ErrUnsupported
	}
	if v == nil {
		return nil, nil //nolint:nilnil // a nil value is the null literal, not a missing result
	}
	if n, ok := v.(json.Number); ok {
		return normalizeNumber(n)
	}
	x := reflect.ValueOf(v)
	switch x.Kind() {
	case reflect.String:
		if !utf8.ValidString(x.String()) {
			return nil, intact.ErrEncoding
		}
		return x.String(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return x.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u := x.Uint()
		if u > math.MaxInt64 {
			return nil, intact.ErrOutOfRange
		}
		return int64(u), nil
	case reflect.Bool:
		return x.Bool(), nil
	case reflect.Float32, reflect.Float64:
		return x.Float(), nil
	case reflect.Array, reflect.Slice:
		return normalizeList(x, depth)
	case reflect.Map:
		return normalizeMap(x, depth)
	case reflect.Struct:
		return v, nil
	default:
		return nil, intact.ErrUnsupported
	}
}

func normalizeList(x reflect.Value, depth int) ([]any, error) {
	a := make([]any, x.Len())
	for i := range a {
		elem, err := normalize(x.Index(i).Interface(), depth+1)
		if err != nil {
			return nil, err
		}
		a[i] = elem
	}
	return a, nil
}

func normalizeMap(x reflect.Value, depth int) (map[string]any, error) {
	if x.Type().Key().Kind() != reflect.String {
		return nil, intact.ErrTypeMismatch
	}
	m := make(map[string]any, x.Len())
	it := x.MapRange()
	for it.Next() {
		k := it.Key().String()
		if !utf8.ValidString(k) {
			return nil, intact.ErrEncoding
		}
		elem, err := normalize(it.Value().Interface(), depth+1)
		if err != nil {
			return nil, err
		}
		m[k] = elem
	}
	return m, nil
}
