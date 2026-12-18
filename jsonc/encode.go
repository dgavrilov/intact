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
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/jsonc/internal/parser"
)

// layout describes how a new array or object is written. On one line, the
// separators follow the nearby members. Over several lines, each member gets
// its own line, indented by one unit for each level below the start line.
type layout struct {
	multiline    bool
	indent, unit []byte
	nl           string
	colon, comma []byte
}

// valueLayout follows the layout of the replaced container, or of the parent
// for a scalar, a new member and a new element. An empty parent on one line
// takes the separators of the root.
func valueLayout(src []byte, root *core.Item, c *core.Change) *layout {
	l := &layout{unit: indentUnit(src)}
	style, at := layoutAnchor(c)
	if at >= 0 {
		l.indent = indent(src, at)
	} else {
		at = style.Start
		l.indent = slices.Concat(indent(src, at), l.unit)
	}
	l.multiline = bytes.IndexByte(src[style.Start:style.End], '\n') >= 0
	l.nl = newline(src, at)
	if len(style.Children) == 0 && !l.multiline && len(root.Children) > 0 {
		style = root
	}
	l.colon, l.comma = separators(src, style, l.multiline)
	return l
}

// layoutAnchor returns the item whose layout a new value follows and the start
// of the entry whose line gives the indentation. For an empty parent the start is -1.
func layoutAnchor(c *core.Change) (*core.Item, int) {
	if t := c.Target; c.Op == core.OpSet && t != nil {
		if len(t.Children) > 0 || c.Parent == nil {
			return t, t.Meta.(*entry).start
		}
		return c.Parent, t.Meta.(*entry).start
	}
	p := c.Parent
	if c.Op == core.OpInsert {
		p = c.Target
	}
	ref := len(p.Children) - 1
	if c.Op == core.OpInsert {
		ref = min(c.Index, ref)
	}
	if ref < 0 {
		return p, -1
	}
	return p, p.Children[ref].Meta.(*entry).start
}

// separators returns the colon of a member and the blanks after a comma.
func separators(src []byte, p *core.Item, multiline bool) ([]byte, []byte) {
	var colonGap, commaGap []byte
	if len(p.Children) > 1 {
		gap := src[p.Children[0].Meta.(*entry).comma+1 : p.Children[1].Meta.(*entry).start]
		if len(bytes.Trim(gap, " \t")) == 0 {
			commaGap = gap
		}
	}
	switch {
	case p.Kind == intact.Object:
		colonGap = colon(src, p)
	case multiline || len(commaGap) > 0:
		colonGap = []byte(": ")
	default:
		colonGap = []byte(":")
	}
	if commaGap == nil && bytes.HasSuffix(colonGap, []byte(" ")) {
		commaGap = []byte(" ")
	}
	return colonGap, commaGap
}

func (l *layout) appendValue(dst []byte, value any, depth int) ([]byte, error) {
	switch x := value.(type) {
	case []any:
		if len(x) == 0 {
			return append(dst, '[', ']'), nil
		}
		dst = append(dst, '[')
		for i, v := range x {
			dst = l.appendGap(dst, i, depth+1)
			var err error
			if dst, err = l.appendValue(dst, v, depth+1); err != nil {
				return nil, err
			}
		}
		return append(l.appendGap(dst, -1, depth), ']'), nil
	case map[string]any:
		if len(x) == 0 {
			return append(dst, '{', '}'), nil
		}
		dst = append(dst, '{')
		// Sorted keys give deterministic output.
		for i, k := range slices.Sorted(maps.Keys(x)) {
			dst = l.appendGap(dst, i, depth+1)
			dst = append(parser.AppendString(dst, k), l.colon...)
			var err error
			if dst, err = l.appendValue(dst, x[k], depth+1); err != nil {
				return nil, err
			}
		}
		return append(l.appendGap(dst, -1, depth), '}'), nil
	}
	return appendScalar(dst, value)
}

// appendGap writes the comma before member i and the blanks or the line break
// and indentation before it. With i < 0 it writes the gap before a closing bracket.
func (l *layout) appendGap(dst []byte, i, depth int) []byte {
	if i > 0 {
		dst = append(dst, ',')
	}
	if !l.multiline {
		if i > 0 {
			dst = append(dst, l.comma...)
		}
		return dst
	}
	dst = append(dst, l.nl...)
	dst = append(dst, l.indent...)
	for range depth {
		dst = append(dst, l.unit...)
	}
	return dst
}

// Preserve the distinction between an integer and a whole-valued float.
// encoding/json drops the decimal in 1.0.
func appendScalar(dst []byte, value any) ([]byte, error) {
	switch x := value.(type) {
	case nil:
		return append(dst, "null"...), nil
	case string:
		return parser.AppendString(dst, x), nil
	case bool:
		return strconv.AppendBool(dst, x), nil
	case json.Number:
		return append(dst, x...), nil
	case int64:
		return strconv.AppendInt(dst, x, 10), nil
	case float64:
		return appendFloat(dst, x)
	default:
		return nil, fmt.Errorf("%w: JSON value %T", intact.ErrUnsupported, value)
	}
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
