package core_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// jsonBackend is a minimal JSON backend. It keeps key order and records the
// operations that reach Apply.
type jsonBackend struct{ log *[]string }

func (b jsonBackend) Parse(text []byte) (*core.Item, error) {
	dec := json.NewDecoder(bytes.NewReader(text))
	dec.UseNumber()
	x, err := parseItem(dec)
	if err != nil {
		return nil, err
	}
	if _, err = dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("trailing data: %w", err)
	}
	return x, nil
}

func parseItem(dec *json.Decoder) (*core.Item, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		x := &core.Item{Kind: intact.Array}
		if t == '{' {
			x.Kind = intact.Object
		}
		for dec.More() {
			if x.Kind == intact.Object {
				k, e := dec.Token()
				if e != nil {
					return nil, e
				}
				x.Keys = append(x.Keys, k.(string))
			}
			child, e := parseItem(dec)
			if e != nil {
				return nil, e
			}
			x.Children = append(x.Children, child)
		}
		_, err = dec.Token()
		return x, err
	case json.Number:
		if i, e := strconv.ParseInt(t.String(), 10, 64); e == nil {
			return &core.Item{Kind: intact.Integer, Scalar: i}, nil
		}
		f, e := t.Float64()
		return &core.Item{Kind: intact.Float, Scalar: f}, e
	case string:
		return &core.Item{Kind: intact.String, Scalar: t}, nil
	case bool:
		return &core.Item{Kind: intact.Bool, Scalar: t}, nil
	default:
		return &core.Item{Kind: intact.Null}, nil
	}
}

func render(x *core.Item) []byte {
	var out []byte
	switch x.Kind {
	case intact.Object:
		out = append(out, '{')
		for i, k := range x.Keys {
			if i > 0 {
				out = append(out, ',')
			}
			out = strconv.AppendQuote(out, k)
			out = append(out, ':')
			out = append(out, render(x.Children[i])...)
		}
		return append(out, '}')
	case intact.Array:
		out = append(out, '[')
		for i, c := range x.Children {
			if i > 0 {
				out = append(out, ',')
			}
			out = append(out, render(c)...)
		}
		return append(out, ']')
	case intact.String:
		return strconv.AppendQuote(out, x.Scalar.(string))
	case intact.Integer:
		return strconv.AppendInt(out, x.Scalar.(int64), 10)
	case intact.Float:
		s := strconv.FormatFloat(x.Scalar.(float64), 'f', -1, 64)
		if !bytes.ContainsAny([]byte(s), ".") {
			s += ".0"
		}
		return append(out, s...)
	case intact.Bool:
		return strconv.AppendBool(out, x.Scalar.(bool))
	default:
		return append(out, "null"...)
	}
}

var errRender = errors.New("value cannot be rendered")

func build(v any) (*core.Item, error) {
	switch t := v.(type) {
	case nil:
		return &core.Item{Kind: intact.Null}, nil
	case string:
		return &core.Item{Kind: intact.String, Scalar: t}, nil
	case int64:
		return &core.Item{Kind: intact.Integer, Scalar: t}, nil
	case float64:
		return &core.Item{Kind: intact.Float, Scalar: t}, nil
	case bool:
		return &core.Item{Kind: intact.Bool, Scalar: t}, nil
	case []any:
		x := &core.Item{Kind: intact.Array}
		for _, e := range t {
			c, err := build(e)
			if err != nil {
				return nil, err
			}
			x.Children = append(x.Children, c)
		}
		return x, nil
	case map[string]any:
		x := &core.Item{Kind: intact.Object}
		for _, k := range slices.Sorted(maps.Keys(t)) {
			c, err := build(t[k])
			if err != nil {
				return nil, err
			}
			x.Keys = append(x.Keys, k)
			x.Children = append(x.Children, c)
		}
		return x, nil
	}
	return nil, errRender
}

func clone(x *core.Item) *core.Item {
	y := *x
	y.Keys = slices.Clone(x.Keys)
	y.Children = make([]*core.Item, len(x.Children))
	for i, c := range x.Children {
		y.Children[i] = clone(c)
	}
	return &y
}

func (b jsonBackend) Apply(_ []byte, root *core.Item, c core.Change) ([]byte, error) {
	if b.log != nil {
		*b.log = append(*b.log, fmt.Sprintf("%s %v", c.Op, c.Path))
	}
	root = clone(root)
	if len(c.Path) == 0 {
		if c.Op != core.OpSet {
			return nil, intact.ErrUnsupported
		}
		x, err := build(c.Value)
		if err != nil {
			return nil, err
		}
		return render(x), nil
	}
	parent := root
	for _, step := range c.Path[:len(c.Path)-1] {
		parent = child(parent, step)
	}
	if err := edit(parent, c); err != nil {
		return nil, err
	}
	return render(root), nil
}

func child(x *core.Item, step any) *core.Item {
	if k, ok := step.(string); ok {
		return x.Children[slices.Index(x.Keys, k)]
	}
	return x.Children[step.(int)]
}

func edit(parent *core.Item, c core.Change) error {
	last := c.Path[len(c.Path)-1]
	i, isIndex := last.(int)
	if !isIndex {
		i = slices.Index(parent.Keys, last.(string))
	}
	switch c.Op {
	case core.OpSet:
		x, err := build(c.Value)
		if err != nil {
			return err
		}
		if i < 0 {
			parent.Keys = append(parent.Keys, last.(string))
			parent.Children = append(parent.Children, x)
		} else {
			parent.Children[i] = x
		}
	case core.OpDelete:
		if !isIndex {
			parent.Keys = slices.Delete(parent.Keys, i, i+1)
		}
		parent.Children = slices.Delete(parent.Children, i, i+1)
	case core.OpRename:
		parent.Keys[i] = c.Name
	case core.OpInsert:
		x, err := build(c.Value)
		if err != nil {
			return err
		}
		target := parent.Children[i]
		target.Children = slices.Insert(target.Children, c.Index, x)
	default:
		return intact.ErrUnsupported
	}
	return nil
}

func (jsonBackend) Comments([]byte, *core.Item, []any, *core.Item) (intact.Comments, error) {
	return intact.Comments{}, nil
}

// strictBackend rejects null values.
type strictBackend struct{ jsonBackend }

func (strictBackend) RejectNull() bool { return true }
