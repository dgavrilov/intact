package toml

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// tables sets the extents of the entries below n, a table, an array of tables
// or the root. It returns the first and the last index of the explicit headers
// in the subtree of n and their count. A subtree is one region when no other
// header lies between its own ones.
// The chain holds the items that the steps of path select.
func (s source) tables(root, n *core.Item, path []any, chain, headers []*core.Item) (lo, hi, count int) {
	lo, hi = len(headers), -1
	if m := info(n); m.row.hi != 0 {
		lo, hi, count = int(m.index), int(m.index), 1
	}
	depth := len(path)
	for i, c := range n.Children {
		if c.Start >= 0 {
			s.entry(c)
			continue
		}
		var part any = i
		if n.Kind == intact.Object {
			part = n.Keys[i]
		}
		path = append(path[:depth], part)
		chain = append(chain[:depth], c)
		l, h, k := s.tables(root, c, path, chain, headers)
		lo, hi, count = min(lo, l), max(hi, h), count+k
		// Without a header of its own, a table is an implicit prefix: its
		// new keys go to a section after the last region of its scope.
		if k == 0 || h-l+1 != k || info(c).row.hi == 0 && c.Kind != intact.Array {
			continue
		}
		c.From = s.head(info(headers[l])).lo
		c.To, _ = s.regionEnd(headers[h])
		if n.Kind == intact.Object {
			s.widen(root, n, i, path, chain)
		}
	}
	return lo, hi, count
}

// entry sets the extent of a pair or an inline element and of its contents.
// A line of a table ends with its line break. An inline element ends with its
// value, unless it owns the rest of the line: then the comma, the comment and
// the line break are its own.
func (s source) entry(n *core.Item) {
	m := info(n)
	n.From, n.To = s.head(m).lo, m.row.hi
	if !inline(m.owner) {
		n.To = s.after(m.row.hi)
	} else if r, ok := s.lineComment(m); ok {
		n.To = s.after(r.hi)
	}
	s.inlineEntries(n)
}

func (s source) inlineEntries(n *core.Item) {
	for _, c := range n.Children {
		if c.Start >= 0 {
			s.entry(c)
		} else {
			s.inlineEntries(c) // dotted keys define an implicit table
		}
	}
}

// widen extends the extent of the child i of parent over the place where
// addPair puts it as a pair: replacing a table by another value or deleting
// the last element of an array of tables moves it there. A move that
// reorders the keys of parent is rejected anyway and keeps the extent exact.
func (s source) widen(root, parent *core.Item, i int, path []any, chain []*core.Item) {
	n := parent.Children[i]
	at := s.addPairAt(root, chain[:len(path)-1], path, nil)[0].lo
	if n.From <= at && at <= n.To {
		return
	}
	// Deleting the last element does not check the keys of parent.
	last := n.Kind == intact.Array && len(n.Children) == 1
	keys := parent.Children
	if !last && (i > 0 && info(keys[i-1]).keys[0].lo > at || i+1 < len(keys) && info(keys[i+1]).keys[0].lo < at) {
		return
	}
	n.From, n.To = min(n.From, at), max(n.To, at)
}
