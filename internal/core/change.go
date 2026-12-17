package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
)

// Operation is a checked mutation. Only the exported operations reach a backend.
type Operation uint8

// Operations passed to Backend.Apply. Unexported values are resolved before that call.
const (
	OpSet Operation = iota + 1
	OpDelete
	OpRename
	OpInsert
	OpComments
	opAppend
	opHead
	opLine
	opFoot
)

// String returns the operation name used in diagnostics.
func (op Operation) String() string {
	names := [...]string{
		OpSet: "set", OpDelete: "delete", OpRename: "rename", OpInsert: "insert",
		OpComments: "comments", opAppend: "append", opHead: "head", opLine: "line", opFoot: "foot",
	}
	if op == 0 || int(op) >= len(names) {
		return "unknown"
	}
	return names[op]
}

// Set replaces the value or adds one key to an existing mapping.
func (n Node) Set(v any) error { return n.change(Change{Op: OpSet, Value: v}) }

// Delete removes a mapping entry or array element. Missing keys are a no-op.
func (n Node) Delete() error { return n.change(Change{Op: OpDelete}) }

// Rename changes a mapping key without replacing a sibling.
func (n Node) Rename(name string) error { return n.change(Change{Op: OpRename, Name: name}) }

// Insert adds an element before index, including at the end of an array.
func (n Node) Insert(index int, v any) error {
	return n.change(Change{Op: OpInsert, Index: index, Value: v})
}

// Append adds one element at the end of an array.
func (n Node) Append(v any) error { return n.change(Change{Op: opAppend, Value: v}) }

// SetComments replaces all comment fields of the selected node.
func (n Node) SetComments(c intact.Comments) error {
	return n.change(Change{Op: OpComments, Comments: c})
}

// SetLineComment replaces the same-line comment. An empty string clears it.
func (n Node) SetLineComment(text string) error {
	return n.change(Change{Op: opLine, Comments: intact.Comments{Line: text}})
}

// SetHeadComment replaces the contiguous preceding comment block.
func (n Node) SetHeadComment(lines ...string) error {
	return n.change(Change{Op: opHead, Comments: intact.Comments{Head: lines}})
}

// SetFootComment replaces the trailing comment block.
func (n Node) SetFootComment(lines ...string) error {
	return n.change(Change{Op: opFoot, Comments: intact.Comments{Foot: lines}})
}

func (n Node) change(c Change) error {
	if err := n.d.ready(); err != nil {
		return err
	}
	if n.d.active != nil {
		return n.d.active.abort(intact.ErrTransaction)
	}
	if tx := n.d.tx; tx != nil {
		if tx.closed {
			return intact.ErrTransaction
		}
		if tx.failure != nil {
			return tx.failure
		}
	}
	if err := n.apply(c); err != nil {
		return n.d.tx.abort(fmt.Errorf("%s %v: %w", c.Op, n.path, err))
	}
	return nil
}

func (d *Document) nullable() bool {
	policy, ok := d.backend.(interface{ RejectNull() bool })
	return !ok || !policy.RejectNull()
}

func (n Node) apply(c Change) error {
	c.Path = n.path
	var err error
	c.Parent, c.Target, err = n.resolve()
	if errors.Is(err, intact.ErrNotFound) {
		if c.Op == OpDelete {
			return nil
		}
		if c.Op == OpSet {
			c.Parent, err = n.parent()
		}
	}
	if err != nil {
		return err
	}
	noop, err := n.check(&c)
	if err != nil || noop {
		return err
	}
	return n.d.commit(c)
}

// parent resolves the node that contains n.
func (n Node) parent() (*Item, error) {
	_, x, err := Node{d: n.d, path: n.path[:len(n.path)-1]}.resolve()
	return x, err
}

// check validates c and converts it to an exported operation. It reports true when c changes nothing.
func (n Node) check(c *Change) (bool, error) {
	switch c.Op {
	case OpRename:
		return checkRename(c)
	case OpDelete:
		if c.Parent == nil {
			return false, intact.ErrUnsupported
		}
	case OpInsert, opAppend:
		if err := checkInsert(c); err != nil {
			return false, err
		}
	case OpComments, opHead, opFoot, opLine:
		return n.checkComments(c)
	}
	if c.Op == OpSet || c.Op == OpInsert {
		return n.checkValue(c)
	}
	return false, nil
}

func checkRename(c *Change) (bool, error) {
	if c.Parent == nil || c.Parent.Kind != intact.Object {
		return false, intact.ErrTypeMismatch
	}
	if c.Name == c.Path[len(c.Path)-1] {
		return true, nil
	}
	if slices.Contains(c.Parent.Keys, c.Name) {
		return false, intact.ErrAlreadyExists
	}
	if !utf8.ValidString(c.Name) {
		return false, intact.ErrEncoding
	}
	return false, nil
}

func checkInsert(c *Change) error {
	if c.Target.Kind != intact.Array {
		return intact.ErrTypeMismatch
	}
	if c.Op == opAppend {
		c.Op = OpInsert
		c.Index = len(c.Target.Children)
	}
	if c.Index < 0 || c.Index > len(c.Target.Children) {
		return intact.ErrOutOfRange
	}
	return nil
}

func (n Node) checkComments(c *Change) (bool, error) {
	old, err := n.Comments()
	if err != nil {
		return false, err
	}
	next := mergeComments(old, c)
	if sameComments(next, old) {
		return true, nil
	}
	if badChange(old, next) {
		return false, intact.ErrUnsupported
	}
	c.Op = OpComments
	c.Comments = next
	return false, nil
}

// mergeComments replaces the comment fields that c selects.
func mergeComments(old intact.Comments, c *Change) intact.Comments {
	switch c.Op {
	case opHead:
		old.Head = c.Comments.Head
	case opLine:
		old.Line = c.Comments.Line
	case opFoot:
		old.Foot = c.Comments.Foot
	default:
		return c.Comments
	}
	return old
}

// badChange validates only the fields that differ from the current comments.
func badChange(old, next intact.Comments) bool {
	return next.Line != old.Line && badComment(next.Line) ||
		!slices.Equal(next.Head, old.Head) && slices.ContainsFunc(next.Head, badComment) ||
		!slices.Equal(next.Foot, old.Foot) && slices.ContainsFunc(next.Foot, badComment)
}

func badComment(s string) bool { return strings.ContainsAny(s, "\r\n\x00") || !utf8.ValidString(s) }

func (n Node) checkValue(c *Change) (bool, error) {
	v, err := normalize(c.Value, 0)
	if err != nil {
		return false, err
	}
	// A format can give its own types the form they take after a reparse.
	if f, ok := n.d.backend.(interface{ Normalize(any) (any, error) }); ok {
		if v, err = f.Normalize(v); err != nil {
			return false, err
		}
	}
	c.Value = v
	if c.Op == OpSet && c.Target != nil && equalValue(c.Target, v) {
		return true, nil
	}
	if v == nil && !n.d.nullable() {
		return false, intact.ErrUnsupported
	}
	return false, nil
}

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

// number converts n to int64 or a finite float64. An integer outside int64 and
// a value outside float64 keep their token, so precision is never lost.
func number(n json.Number) any {
	if i, err := n.Int64(); err == nil {
		return i
	}
	if !strings.ContainsAny(string(n), ".eE") {
		return n
	}
	if f, err := n.Float64(); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return f
	}
	return n
}

// Limit recursive input from user-owned containers, including cyclic slices and maps.
func normalize(v any, depth int) (any, error) {
	if depth > 256 {
		return nil, intact.ErrUnsupported
	}
	if v == nil {
		return nil, nil //nolint:nilnil // a nil value is the null literal, not a missing result
	}
	if n, ok := v.(json.Number); ok {
		return number(n), nil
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
