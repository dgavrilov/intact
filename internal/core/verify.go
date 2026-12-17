package core

import (
	"bytes"
	"slices"

	"github.com/dgavrilov/intact"
)

// Keep the boundary of the last line without normalizing any other newline.
func preserveEnding(before, after []byte) []byte {
	if len(before) == 0 || len(after) == 0 {
		return after
	}
	terminated := before[len(before)-1] == '\n'
	if terminated == (after[len(after)-1] == '\n') {
		return after
	}
	if !terminated {
		return bytes.TrimSuffix(after[:len(after)-1], []byte("\r"))
	}
	if bytes.HasSuffix(before, []byte("\r\n")) {
		return append(after, '\r', '\n')
	}
	return append(after, '\n')
}

func sameComments(a, b intact.Comments) bool {
	return a.Line == b.Line && slices.Equal(a.Head, b.Head) && slices.Equal(a.Foot, b.Foot)
}

// verify checks d against old with c applied: the values of the whole tree,
// the bytes outside the footprint of c, and the comments and key order of the
// untouched siblings.
func (d *Document) verify(old *Document, c Change) bool {
	if !sameValue(expect(old.root, c), value(d.root)) {
		return false
	}
	if !keepsOutside(old.text, d.text, footprint(old.root, len(old.text), c)) {
		return false
	}
	if !d.keepsSiblings(old, c) {
		return false
	}
	if c.Op != OpComments {
		return true
	}
	_, target, err := Node{d: d, path: c.Path}.resolve()
	if err != nil {
		return false
	}
	got, err := d.backend.Comments(d.text, d.root, c.Path, target)
	return err == nil && sameComments(got, c.Comments)
}

// expect returns the native value of old with c applied.
func expect(old *Item, c Change) any {
	root := value(old)
	switch {
	case c.Op == OpComments:
		return root
	case c.Op == OpInsert:
		return update(root, c.Path, func(v any) any { return slices.Insert(v.([]any), c.Index, c.Value) })
	case len(c.Path) == 0:
		return c.Value
	}
	last := c.Path[len(c.Path)-1]
	return update(root, c.Path[:len(c.Path)-1], func(v any) any { return editParent(v, last, c) })
}

// update replaces the value at path with fn of that value. The path was resolved before.
func update(v any, path []any, fn func(any) any) any {
	if len(path) == 0 {
		return fn(v)
	}
	if a, ok := v.([]any); ok {
		i := path[0].(int)
		a[i] = update(a[i], path[1:], fn)
		return a
	}
	m := v.(map[string]any)
	key := path[0].(string)
	m[key] = update(m[key], path[1:], fn)
	return m
}

// editParent applies a set, delete or rename of step to its container.
func editParent(parent, step any, c Change) any {
	if a, ok := parent.([]any); ok {
		i := step.(int)
		if c.Op == OpDelete {
			return slices.Delete(a, i, i+1)
		}
		a[i] = c.Value
		return a
	}
	m := parent.(map[string]any)
	key := step.(string)
	switch c.Op {
	case OpDelete:
		delete(m, key)
	case OpRename:
		m[c.Name] = m[key]
		delete(m, key)
	default:
		m[key] = c.Value
	}
	return m
}

// sameValue compares native values with the scalar rules of sameScalar.
func sameValue(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			if w, found := y[k]; !found || !sameValue(v, w) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		return ok && slices.EqualFunc(x, y, sameValue)
	}
	return sameScalar(a, b)
}
