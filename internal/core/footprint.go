package core

import (
	"cmp"
	"slices"

	"github.com/dgavrilov/intact"
)

// span is a half-open byte range of the old text.
type span struct{ from, to int }

func extentOf(x *Item) (span, bool) { return span{x.From, x.To}, x.To > x.From }

// valueEnd is the first byte after the value of x when its token is known.
// A separator or a comment after it can belong to the edit of a neighbour.
func valueEnd(x *Item) int {
	if x.Start >= 0 && x.End > x.Start && x.End <= x.To {
		return x.End
	}
	return x.To
}

// footprint returns the ranges of the old text that c may change. An edit is
// valid when some range holds all changed bytes.
func footprint(root *Item, size int, c Change) []span {
	whole := []span{{0, size}}
	container := c.Parent
	if c.Op == OpInsert {
		container = c.Target
	}
	if container == nil {
		return whole
	}
	bounds, ok := extentOf(container)
	if !ok || container == root {
		bounds = span{0, size}
	}
	order, ordered := sourceOrder(container.Children)
	if c.Op != OpInsert && c.Target != nil && c.Op != OpDelete {
		return entryFootprint(bounds, order, ordered, c)
	}
	if !ordered {
		return []span{bounds}
	}
	if c.Op == OpDelete {
		i := slices.Index(order, c.Target)
		return []span{gap(bounds, order, i-1, i+1)}
	}
	gaps := make([]span, 0, len(order)+1)
	for i := 0; i <= len(order); i++ {
		gaps = append(gaps, gap(bounds, order, i-1, i))
	}
	return gaps
}

// entryFootprint is the extent of an existing target. A new head comment can
// also replace the blank after the previous separator.
func entryFootprint(bounds span, order []*Item, ordered bool, c Change) []span {
	s, known := extentOf(c.Target)
	if !known {
		return []span{bounds}
	}
	if c.Op == OpComments && ordered {
		s.from = gap(bounds, order, slices.Index(order, c.Target)-1, len(order)).from
	}
	return []span{s}
}

// gap runs from the value end of order[prev] to the start of order[next].
// An index outside order selects the matching parent bound.
func gap(bounds span, order []*Item, prev, next int) span {
	g := bounds
	if prev >= 0 {
		g.from = valueEnd(order[prev])
	}
	if next < len(order) {
		g.to = order[next].From
	}
	return g
}

// sourceOrder sorts children by position. It fails when an extent is unknown
// or two extents overlap, for example a TOML table split by another table.
func sourceOrder(children []*Item) ([]*Item, bool) {
	order := slices.Clone(children)
	for _, x := range order {
		if _, ok := extentOf(x); !ok {
			return nil, false
		}
	}
	slices.SortFunc(order, func(a, b *Item) int { return cmp.Compare(a.From, b.From) })
	for i := 1; i < len(order); i++ {
		if order[i-1].To > order[i].From {
			return nil, false
		}
	}
	return order, true
}

// keepsOutside reports whether after equals before outside one of the ranges.
func keepsOutside(before, after []byte, ranges []span) bool {
	n := min(len(before), len(after))
	prefix := 0
	for prefix < n && before[prefix] == after[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < n && before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}
	for _, r := range ranges {
		tail := len(before) - r.to
		if r.from <= prefix && tail <= suffix && r.from+tail <= len(after) {
			return true
		}
	}
	return false
}

// keepsSiblings checks that the siblings of the changed entry keep their
// comments and that object keys keep their relative order.
func (d *Document) keepsSiblings(old *Document, c Change) bool {
	path := c.Path
	if c.Op != OpInsert {
		if len(path) == 0 {
			return true
		}
		path = path[:len(path)-1]
	}
	_, before, err := Node{d: old, path: path}.resolve()
	if err != nil {
		return true
	}
	_, after, err := Node{d: d, path: path}.resolve()
	if err != nil || before.Kind != after.Kind {
		return false
	}
	var last any
	if len(c.Path) > 0 {
		last = c.Path[len(c.Path)-1]
	}
	switch before.Kind {
	case intact.Object:
		key, _ := last.(string)
		return d.keepsMembers(old, c, path, before, after, key)
	case intact.Array:
		return d.keepsElements(old, c, path, before, after, last)
	}
	return true
}

func without(keys []string, key string) []string {
	return slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return k == key })
}

func (d *Document) keepsMembers(old *Document, c Change, path []any, before, after *Item, key string) bool {
	want, got := before.Keys, after.Keys
	switch {
	case c.Op == OpDelete:
		want = without(want, key)
	case c.Op == OpRename:
		want = slices.Clone(want)
		want[slices.Index(want, key)] = c.Name
	case c.Op == OpSet && c.Target == nil:
		got = without(got, key)
	}
	if !slices.Equal(want, got) {
		return false
	}
	// Order is verified above. Only an insertion or deletion shifts siblings.
	j := 0
	for i, k := range before.Keys {
		if k == key {
			if c.Op != OpDelete {
				j++
			}
			continue
		}
		if after.Keys[j] == key {
			j++
		}
		sibling := append(slices.Clip(path), k)
		if !d.sameSiblingComments(old, sibling, sibling, before.Children[i], after.Children[j]) {
			return false
		}
		j++
	}
	return true
}

func (d *Document) keepsElements(old *Document, c Change, path []any, before, after *Item, last any) bool {
	at, _ := last.(int)
	if c.Op == OpInsert {
		at = c.Index
	}
	for i, x := range before.Children {
		j := i
		switch {
		case c.Op == OpInsert && i >= at:
			j++
		case c.Op == OpInsert:
		case i == at:
			continue
		case c.Op == OpDelete && i > at:
			j--
		}
		if j >= len(after.Children) {
			return false
		}
		if !d.sameSiblingComments(old, append(slices.Clip(path), i), append(slices.Clip(path), j), x, after.Children[j]) {
			return false
		}
	}
	return true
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
