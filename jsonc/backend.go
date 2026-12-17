package jsonc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/tailscale/hujson"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

type backend struct{ strict bool }

// entry records the bounds of the gaps on either side of a member. For an
// array, start is the value's own start. A zero comma means no separator.
type entry struct {
	start, keyEnd int
	prev, next    int
	comma, index  int
}

func (b backend) Parse(src []byte) (*core.Item, error) {
	v, err := hujson.Parse(src)
	// hujson requires a final LF for // comments. Supply it to the parser
	// only; token offsets and the original document still exclude it.
	if !b.strict && errors.Is(err, io.ErrUnexpectedEOF) && bytes.Contains(src[lineStart(src, len(src)):], []byte("//")) {
		v, err = hujson.Parse(append(slices.Clip(src), '\n'))
	}
	if err != nil {
		return nil, fmt.Errorf("JSONC: %w", err)
	}
	if b.strict && !v.IsStandard() {
		return nil, fmt.Errorf("strict JSON does not allow comments or trailing commas")
	}
	return item(src, v, entry{start: v.StartOffset, next: len(src), index: -1})
}

func item(src []byte, v hujson.Value, e entry) (*core.Item, error) {
	n := &core.Item{Start: v.StartOffset, End: v.EndOffset, Meta: e}
	var err error
	switch value := v.Value.(type) {
	case hujson.Literal:
		err = setLiteral(n, value)
	case *hujson.Object:
		err = setMembers(src, n, value)
	case *hujson.Array:
		err = setElements(src, n, value)
	}
	if err != nil {
		return nil, err
	}
	return n, nil
}

func setLiteral(n *core.Item, value hujson.Literal) error {
	switch value.Kind() {
	case 'n':
		n.Kind = intact.Null
	case 't', 'f':
		n.Kind, n.Scalar = intact.Bool, value.Bool()
	case '"':
		n.Kind, n.Scalar = intact.String, value.String()
	case '0':
		var err error
		if bytes.ContainsAny(value, ".eE") {
			n.Kind = intact.Float
			n.Scalar, err = strconv.ParseFloat(string(value), 64)
		} else {
			n.Kind = intact.Integer
			n.Scalar, err = strconv.ParseInt(string(value), 10, 64)
		}
		if errors.Is(err, strconv.ErrRange) {
			n.Scalar = json.Number(value)
		} else if err != nil {
			return fmt.Errorf("number at byte %d: %w", n.Start, err)
		}
	}
	return nil
}

func setMembers(src []byte, n *core.Item, obj *hujson.Object) error {
	count := len(obj.Members)
	n.Kind = intact.Object
	n.Keys = make([]string, count)
	n.Children = make([]*core.Item, count)
	seen := make(map[string]bool, count)
	prev := n.Start + 1
	for i := range obj.Members {
		m := &obj.Members[i]
		key := m.Name.Value.(hujson.Literal).String()
		if seen[key] {
			return fmt.Errorf("duplicate key %q at byte %d", key, m.Name.StartOffset)
		}
		seen[key] = true
		n.Keys[i] = key
		e := entry{start: m.Name.StartOffset, keyEnd: m.Name.EndOffset, prev: prev, next: n.End - 1, index: i}
		if i+1 < count {
			e.next = obj.Members[i+1].Name.StartOffset
		}
		if err := setChild(src, n, m.Value, e); err != nil {
			return err
		}
		prev = m.Value.EndOffset
	}
	return nil
}

func setElements(src []byte, n *core.Item, arr *hujson.Array) error {
	count := len(arr.Elements)
	n.Kind = intact.Array
	n.Children = make([]*core.Item, count)
	prev := n.Start + 1
	for i, val := range arr.Elements {
		e := entry{start: val.StartOffset, prev: prev, next: n.End - 1, index: i}
		if i+1 < count {
			e.next = arr.Elements[i+1].StartOffset
		}
		if err := setChild(src, n, val, e); err != nil {
			return err
		}
		prev = val.EndOffset
	}
	return nil
}

// setChild records the separator after val and stores its item at e.index.
func setChild(src []byte, n *core.Item, val hujson.Value, e entry) error {
	if pos := val.EndOffset + len(val.AfterExtra); src[pos] == ',' {
		e.comma = pos
	}
	c, err := item(src, val, e)
	if err != nil {
		return err
	}
	c.From, c.To = extent(src, c)
	n.Children[e.index] = c
	return nil
}

func (b backend) Apply(src []byte, _ *core.Item, c core.Change) ([]byte, error) {
	switch c.Op {
	case core.OpSet, core.OpInsert:
		value, err := appendValue(nil, c.Value)
		if err != nil {
			return nil, err
		}
		if c.Op == core.OpInsert {
			return insert(src, c.Target, c.Index, value)
		}
		if c.Target != nil {
			return core.Splice(src, c.Target.Start, c.Target.End, value), nil
		}
		key := c.Path[len(c.Path)-1].(string)
		member := append(hujson.String(key), colon(src, c.Parent)...)
		return insert(src, c.Parent, len(c.Parent.Children), append(member, value...))
	case core.OpRename:
		e := c.Target.Meta.(entry)
		return core.Splice(src, e.start, e.keyEnd, hujson.String(c.Name)), nil
	case core.OpDelete:
		return remove(src, c.Parent, c.Target), nil
	case core.OpComments:
		if !b.strict {
			return setComments(src, c.Target, c.Comments)
		}
	}
	return nil, intact.ErrUnsupported
}

// Preserve the distinction between an integer and a whole-valued float, even
// inside a replacement container. encoding/json drops the decimal in 1.0.
func appendValue(dst []byte, value any) ([]byte, error) {
	switch x := value.(type) {
	case nil:
		return append(dst, "null"...), nil
	case string:
		return append(dst, hujson.String(x)...), nil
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
		dst = append(append(dst, hujson.String(k)...), ':')
		var err error
		if dst, err = appendValue(dst, x[k]); err != nil {
			return nil, err
		}
	}
	return append(dst, '}'), nil
}
