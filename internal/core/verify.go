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

// Verify all branches, including those outside the path to the edit.
func (d *Document) verify(old *Document, c Change) bool {
	if !keepsOutside(old, d, c) {
		return false
	}
	if len(c.Path) == 0 && c.Op != OpInsert {
		if c.Op == OpSet {
			return equalValue(d.root, c.Value)
		}
		return sameTree(old.root, d.root) && d.verifyComments(c, d.root)
	}
	path := c.Path
	if c.Op != OpInsert {
		path = path[:len(path)-1]
	}
	// Key order is checked only in the container of the edit. A format can
	// move an entry of an ancestor, for example an emptied TOML table array.
	before, after := old.root, d.root
	for _, step := range path {
		i, j := childIndex(before, step), childIndex(after, step)
		if j < 0 || !sameMembers(before, after, i, j) {
			return false
		}
		before, after = before.Children[i], after.Children[j]
	}
	return d.verifyContainer(old, c, path, before, after)
}

// sameMembers compares a and b without the children at skipA and skipB
// (-1 skips none). Objects compare by key, arrays by position.
func sameMembers(a, b *Item, skipA, skipB int) bool {
	if a.Kind != b.Kind || len(a.Children) != len(b.Children) {
		return false
	}
	if a.Kind == intact.Array || slices.Equal(a.Keys, b.Keys) {
		if skipA != skipB {
			return false
		}
		for i, x := range a.Children {
			if i != skipA && !sameTree(x, b.Children[i]) {
				return false
			}
		}
		return true
	}
	return sameMembersByKey(a, b, skipA, skipB)
}

// sameMembersByKey compares objects whose keys have a different order.
func sameMembersByKey(a, b *Item, skipA, skipB int) bool {
	index := make(map[string]int, len(b.Keys))
	for j, k := range b.Keys {
		index[k] = j
	}
	for i, k := range a.Keys {
		j, ok := index[k]
		if !ok || (i == skipA) != (j == skipB) {
			return false
		}
		if i != skipA && !sameTree(a.Children[i], b.Children[j]) {
			return false
		}
	}
	return true
}

func childIndex(x *Item, step any) int {
	if i, ok := step.(int); ok {
		return i
	}
	return slices.Index(x.Keys, step.(string))
}

// sameTree compares values like the native projection: object key order is
// not part of the value.
func sameTree(a, b *Item) bool {
	if a.Kind == intact.Object || a.Kind == intact.Array {
		return sameMembers(a, b, -1, -1)
	}
	return b.Kind != intact.Object && b.Kind != intact.Array && sameScalar(a.Scalar, b.Scalar)
}

func (d *Document) verifyComments(c Change, target *Item) bool {
	got, err := d.backend.Comments(d.text, d.root, c.Path, target)
	return err == nil && sameComments(got, c.Comments) && (!c.ClearLine || !d.hasLineComment(target))
}

// The changed entry is checked separately. Pair the remaining siblings in
// source order, skipping the old and new positions of the edit, if present.
func (d *Document) verifyContainer(old *Document, c Change, path []any, before, after *Item) bool {
	if before.Kind != after.Kind {
		return false
	}
	from, to := positions(c, before, after)
	if from >= 0 && to >= 0 && from != to {
		return false
	}
	if c.Op != OpDelete {
		if to < 0 || to >= len(after.Children) || !d.verifyTarget(c, after.Children[to]) {
			return false
		}
	}
	return d.verifySiblings(old, path, before, after, from, to)
}

// positions returns the index of the edited entry before and after c; -1
// marks no entry. An existing entry keeps its position.
func positions(c Change, before, after *Item) (from, to int) {
	if c.Op == OpInsert {
		return -1, c.Index
	}
	step := c.Path[len(c.Path)-1]
	from = childIndex(before, step)
	if c.Op == OpDelete {
		return from, -1
	}
	if c.Op == OpRename {
		step = c.Name
	}
	return from, childIndex(after, step)
}

func (d *Document) verifyTarget(c Change, target *Item) bool {
	switch c.Op {
	case OpRename:
		return sameTree(c.Target, target)
	case OpComments:
		return sameTree(c.Target, target) && d.verifyComments(c, target)
	default:
		return equalValue(target, c.Value)
	}
}

func (d *Document) verifySiblings(old *Document, path []any, before, after *Item, from, to int) bool {
	left := make([]any, len(path)+1)
	copy(left, path)
	right := left
	if before.Kind == intact.Array && from != to {
		right = slices.Clone(left)
	}
	j := 0
	for i, x := range before.Children {
		if i == from {
			continue
		}
		if j == to {
			j++
		}
		if j >= len(after.Children) || !sameTree(x, after.Children[j]) {
			return false
		}
		if before.Kind == intact.Object {
			if before.Keys[i] != after.Keys[j] {
				return false
			}
			left[len(path)] = before.Keys[i]
		} else {
			left[len(path)], right[len(path)] = i, j
		}
		if !d.sameSiblingComments(old, left, right, x, after.Children[j]) {
			return false
		}
		j++
	}
	if j == to {
		j++
	}
	return j == len(after.Children)
}

// A sibling must keep every comment it owned. It can gain a comment that had
// no owner before, for example when a deleted neighbour leaves it attached.
// A sibling whose comments are ambiguous before the edit is not checked.
func (d *Document) sameSiblingComments(old *Document, oldPath, newPath []any, before, after *Item) bool {
	want, err := old.backend.Comments(old.text, old.root, oldPath, before)
	if err != nil {
		return true
	}
	got, err := d.backend.Comments(d.text, d.root, newPath, after)
	if err != nil {
		return false
	}
	return (want.Line == "" || want.Line == got.Line) &&
		(len(want.Head) == 0 || slices.Equal(want.Head, got.Head)) &&
		(len(want.Foot) == 0 || slices.Equal(want.Foot, got.Foot))
}
