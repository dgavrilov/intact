package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"iter"
	"slices"

	"github.com/dgavrilov/intact"
)

// Node refers to a path, not a particular revision or array element identity.
type Node struct {
	d    *Document
	path []any
}

// At appends literal path components. Dots and slashes have no special meaning.
func (n Node) At(path ...any) Node { return Node{d: n.d, path: slices.Concat(n.path, path)} }

func (n Node) read() (*Item, error) {
	_, x, err := n.resolve()
	if err != nil {
		return nil, fmt.Errorf("read %v: %w", formatPath(n.path), err)
	}
	return x, nil
}

// Exists reports whether the path resolves, including null values.
func (n Node) Exists() bool { _, _, err := n.resolve(); return err == nil }

// Kind returns Missing for unresolved paths.
func (n Node) Kind() intact.Kind {
	_, x, err := n.resolve()
	if err != nil {
		return intact.Missing
	}
	return x.Kind
}

func typed[T any](n Node, kind intact.Kind) (T, error) {
	var zero T
	x, err := n.read()
	if err != nil {
		return zero, err
	}
	if _, overflow := x.Scalar.(json.Number); overflow && x.Kind == kind {
		return zero, fmt.Errorf("read %v: %w", formatPath(n.path), intact.ErrOutOfRange)
	}
	v, ok := x.Scalar.(T)
	if x.Kind != kind || !ok {
		return zero, fmt.Errorf("read %v: %w", formatPath(n.path), intact.ErrTypeMismatch)
	}
	return v, nil
}

// AsString reads a string without conversion.
func (n Node) AsString() (string, error) { return typed[string](n, intact.String) }

// AsInt reads an integer without conversion.
func (n Node) AsInt() (int64, error) { return typed[int64](n, intact.Integer) }

// AsFloat reads a floating-point number without conversion.
func (n Node) AsFloat() (float64, error) { return typed[float64](n, intact.Float) }

// AsBool reads a boolean without conversion.
func (n Node) AsBool() (bool, error) { return typed[bool](n, intact.Bool) }

func value(x *Item) any {
	switch x.Kind {
	case intact.Object:
		m := make(map[string]any, len(x.Keys))
		for i, k := range x.Keys {
			m[k] = value(x.Children[i])
		}
		return m
	case intact.Array:
		a := make([]any, len(x.Children))
		for i, v := range x.Children {
			a[i] = value(v)
		}
		return a
	}
	return x.Scalar
}

// Value returns an independent native value, slice or map.
func (n Node) Value() (any, error) {
	x, err := n.read()
	if err != nil {
		return nil, err
	}
	return value(x), nil
}

// Decode projects the selected value using JSON field tags and decoding rules.
func (n Node) Decode(dst any) error {
	v, err := n.Value()
	if err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("decode %v: %w: %w", formatPath(n.path), intact.ErrUnsupported, err)
	}
	if err = json.Unmarshal(b, dst); err != nil {
		return fmt.Errorf("decode %v: %w: %w", formatPath(n.path), intact.ErrTypeMismatch, err)
	}
	return nil
}

// Raw returns an independent UTF-8 token. Discontiguous values have no token.
func (n Node) Raw() ([]byte, error) {
	x, err := n.read()
	if err != nil {
		return nil, err
	}
	if x.Start < 0 || x.End < x.Start || x.End > len(n.d.text) {
		return nil, fmt.Errorf("raw %v: %w: value is not one token", formatPath(n.path), intact.ErrUnsupported)
	}
	return bytes.Clone(n.d.text[x.Start:x.End]), nil
}

// Len counts entries in an object or array.
func (n Node) Len() (int, error) {
	x, err := n.read()
	if err != nil {
		return 0, err
	}
	if x.Kind != intact.Object && x.Kind != intact.Array {
		return 0, fmt.Errorf("len %v: %w", formatPath(n.path), intact.ErrTypeMismatch)
	}
	if !x.repeated {
		return len(x.Children), nil
	}
	count := 0
	for i := range x.Keys {
		if !shadowed(x, i) {
			count++
		}
	}
	return count, nil
}

// Members yields keys and paths in source order. Other node kinds yield nothing.
func (n Node) Members() iter.Seq2[string, Node] {
	return func(yield func(string, Node) bool) {
		_, x, err := n.resolve()
		if err != nil || x.Kind != intact.Object {
			return
		}
		for i, k := range x.Keys {
			if shadowed(x, i) {
				continue
			}
			if !yield(k, n.At(k)) {
				return
			}
		}
	}
}

// Elements yields array indexes and paths in ascending order.
func (n Node) Elements() iter.Seq2[int, Node] {
	return func(yield func(int, Node) bool) {
		_, x, err := n.resolve()
		if err != nil || x.Kind != intact.Array {
			return
		}
		for i := range x.Children {
			if !yield(i, n.At(i)) {
				return
			}
		}
	}
}

// Comments returns independent comment bodies without their syntax markers.
func (n Node) Comments() (intact.Comments, error) {
	x, err := n.read()
	if err != nil {
		return intact.Comments{}, err
	}
	c, err := n.d.backend.Comments(n.d.text, n.d.root, n.path, x)
	if err != nil {
		return intact.Comments{}, classify("comments", err)
	}
	c.Head = slices.Clone(c.Head)
	c.Foot = slices.Clone(c.Foot)
	return c, nil
}
