package core

import (
	"bytes"
	"cmp"
	"slices"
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

// A change fits when the bytes on both sides of its allowed span survive.
func keepsOutside(old, next *Document, c Change) bool {
	parent := c.Parent
	if c.Op == OpInsert {
		parent = c.Target
	}
	if parent == nil {
		return true
	}
	bounds, ok := extentOf(parent)
	if !ok || parent == old.root {
		bounds = span{0, len(old.text)}
	}
	before, after := old.text, next.text
	if c.Target != nil && c.Op != OpInsert && c.Op != OpDelete {
		return targetSpan(parent, bounds, c).keeps(before, after)
	}
	order, ordered := sourceOrder(parent.Children)
	if !ordered {
		return bounds.keeps(before, after)
	}
	if c.Op == OpDelete {
		i := slices.Index(order, c.Target)
		return gap(bounds, order, i-1, i+1).keeps(before, after)
	}
	return insertionFits(before, after, bounds, order)
}

// targetSpan is the extent of an existing target. A new head comment can
// also replace the blank after the previous separator.
func targetSpan(parent *Item, bounds span, c Change) span {
	r, known := extentOf(c.Target)
	if !known {
		return bounds
	}
	if c.Op == OpComments {
		if order, ordered := sourceOrder(parent.Children); ordered {
			r.from = gap(bounds, order, slices.Index(order, c.Target)-1, len(order)).from
		}
	}
	return r
}

// insertionFits checks the gaps between entries without materializing them.
func insertionFits(before, after []byte, bounds span, order []*Item) bool {
	n := min(len(before), len(after))
	prefix, suffix := 0, 0
	for prefix < n && before[prefix] == after[prefix] {
		prefix++
	}
	for suffix < n && before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}
	for i := 0; i <= len(order); i++ {
		r := gap(bounds, order, i-1, i)
		tail := len(before) - r.to
		if r.from <= prefix && tail <= suffix && r.from+tail <= len(after) {
			return true
		}
	}
	return false
}

func (r span) keeps(before, after []byte) bool {
	tail := len(before) - r.to
	return r.from+tail <= len(after) && bytes.Equal(before[:r.from], after[:r.from]) && bytes.Equal(before[r.to:], after[len(after)-tail:])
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

// Most formats already store entries in physical order.
func sourceOrder(children []*Item) ([]*Item, bool) {
	for _, x := range children {
		if _, ok := extentOf(x); !ok {
			return nil, false
		}
	}
	less := func(a, b *Item) int { return cmp.Compare(a.From, b.From) }
	order := children
	if !slices.IsSortedFunc(children, less) {
		order = slices.Clone(children)
		slices.SortFunc(order, less)
	}
	for i := 1; i < len(order); i++ {
		if order[i-1].To > order[i].From {
			return nil, false
		}
	}
	return order, true
}
