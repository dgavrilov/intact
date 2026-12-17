package toml

import (
	"cmp"
	"slices"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

type patch struct {
	span
	text []byte
}

// A rename or table edit can touch several disjoint expressions. Keep all
// offsets relative to the original input and copy the untouched gaps once.
func (s source) apply(edits []patch) ([]byte, error) {
	if len(edits) == 1 {
		e := edits[0]
		return core.Splice(s, e.lo, e.hi, e.text), nil
	}
	slices.SortStableFunc(edits, func(a, b patch) int {
		return cmp.Or(cmp.Compare(a.lo, b.lo), cmp.Compare(a.hi, b.hi))
	})
	edits = s.mergeDeletions(edits)
	n := len(s)
	for _, e := range edits {
		n += len(e.text) - (e.hi - e.lo)
	}
	out := make([]byte, 0, max(0, n))
	pos := 0
	for _, e := range edits {
		if e.lo < pos {
			return nil, intact.ErrUnsupported
		}
		out = append(out, s[pos:e.lo]...)
		out = append(out, e.text...)
		pos = e.hi
	}
	return append(out, s[pos:]...), nil
}

// Consecutive dotted members can both claim the same comma. Merge only
// deletions: overlapping replacements are never safe to reorder.
func (s source) mergeDeletions(edits []patch) []patch {
	merged := edits[:0]
	for _, e := range edits {
		last := len(merged) - 1
		if last < 0 || e.lo >= merged[last].hi || len(merged[last].text) != 0 || len(e.text) != 0 {
			merged = append(merged, e)
			continue
		}
		prev := &merged[last]
		prev.hi = max(prev.hi, e.hi)
		if end := s.spaces(prev.hi); end < len(s) && s[end] == '}' {
			prev.lo = s.commaBefore(prev.lo, 0)
		}
	}
	return merged
}

func (s source) newline(pos int) string {
	end := s.after(pos)
	if end == 0 || s[end-1] != '\n' {
		end = s.line(pos)
	}
	if end >= 2 && s[end-2] == '\r' {
		return "\r\n"
	}
	return "\n"
}

func (s source) addLines(at int, text []byte, nl string) patch {
	if at > 0 && s[at-1] != '\n' {
		text = append([]byte(nl), text...)
	} else if len(s) > 0 {
		text = append(text, nl...)
	}
	return patch{span{at, at}, text}
}

func (backend) Apply(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	s := source(src)
	switch c.Op {
	case core.OpRename:
		return s.rename(c.Target, c.Name)
	case core.OpComments:
		return s.changeComments(root, c.Target, c.Comments)
	case core.OpInsert:
		return s.insert(c.Target, c.Index, c.Value)
	case core.OpDelete:
		return s.delete(root, c)
	case core.OpSet:
		return s.set(root, c)
	default:
		return nil, intact.ErrUnsupported
	}
}

func (s source) rename(n *core.Item, name string) ([]byte, error) {
	var edits []patch
	for _, key := range info(n).keys {
		edits = append(edits, patch{key, keyText(name, s[key.lo])})
	}
	return s.apply(edits)
}

func (s source) insert(n *core.Item, index int, value any) ([]byte, error) {
	if n.Start < 0 {
		return s.insertTable(n, index, value)
	}
	text, err := render(nil, value, 0)
	if err != nil {
		return nil, err
	}
	return s.apply(s.insertInline(n, index, text))
}

func (s source) delete(root *core.Item, c core.Change) ([]byte, error) {
	// Removing the only definition of an implicit table or the last
	// [[element]] must leave an explicit empty parent, not a missing path.
	p := c.Parent
	if p.Start < 0 && info(p).row.hi == 0 && len(p.Children) == 1 {
		var empty any = map[string]any{}
		if p.Kind == intact.Array {
			empty = []any{}
		}
		return s.replaceGroup(root, p, c.Path[:len(c.Path)-1], empty)
	}
	return s.apply(s.remove(c.Target))
}

func (s source) set(root *core.Item, c core.Change) ([]byte, error) {
	n := c.Target
	switch {
	case n == root:
		values, ok := c.Value.(map[string]any)
		if !ok {
			return nil, intact.ErrTypeMismatch
		}
		return core.ReconcileMapping(backend{}, s, root, values)
	case n == nil:
		text, err := render(nil, c.Value, 0)
		if err != nil {
			return nil, err
		}
		return s.apply(s.addPair(root, c.Path, text))
	case n.Start < 0:
		return s.replaceGroup(root, n, c.Path, c.Value)
	}
	text, err := render(nil, c.Value, s[n.Start])
	if err != nil {
		return nil, err
	}
	return core.Splice(s, n.Start, n.End, text), nil
}

// rows visits declarations of a logical subtree, not tokens within a value.
func rows(n *core.Item, visit func(*core.Item)) {
	if info(n).row.hi != 0 {
		visit(n)
	}
	if n.Start < 0 {
		for _, child := range n.Children {
			rows(child, visit)
		}
	}
}

func entries(n *core.Item) []*core.Item {
	if n.Kind == intact.Array {
		return n.Children
	}
	return info(n).entries
}

func inline(n *core.Item) bool {
	return n != nil && n.Start >= 0 && info(n).owner != nil
}

func (s source) addPair(root *core.Item, path []any, value []byte) []patch {
	owner, parent, scope := root, root, root
	var prefix []byte
	var anchor *core.Item
	for _, part := range path[:len(path)-1] {
		switch k := part.(type) {
		case int:
			parent = parent.Children[k]
			scope = parent
		case string:
			parent = parent.Children[slices.Index(parent.Keys, k)]
		}
		if info(parent).row.hi != 0 {
			owner, prefix = parent, nil
		} else {
			prefix = append(prefix, keyText(part.(string), 0)...)
			prefix = append(prefix, '.')
		}
	}
	list := entries(owner)
	if len(list) > 0 {
		anchor = list[len(list)-1]
	}
	name := keyText(path[len(path)-1].(string), 0)
	if parent != owner {
		if a, p, ok := s.dottedSibling(list, parent); ok {
			anchor, prefix = a, p
		} else if !inline(owner) {
			// Only headers define parent. A dotted key cannot extend it.
			return s.addSection(root, scope, path, slices.Concat(name, []byte(" = "), value))
		}
	}
	sep := []byte(" = ")
	var indent []byte
	at := s.afterHeader(owner)
	if anchor != nil {
		a := info(anchor)
		sep = s[a.keys[0].hi:anchor.Start]
		if !inline(owner) {
			indent = s[s.line(a.row.lo):a.row.lo]
			at = s.after(a.row.hi)
		}
	}
	text := slices.Concat(indent, prefix, name, sep, value)
	if inline(owner) {
		return s.insertInline(owner, len(list), text)
	}
	return []patch{s.addLines(at, text, s.newline(max(0, at-1)))}
}

// dottedSibling finds the last entry of list that defines parent with a dotted
// key. It returns that entry and its precise prefix, including whitespace and quoting.
func (s source) dottedSibling(list []*core.Item, parent *core.Item) (*core.Item, []byte, bool) {
	for _, k := range slices.Backward(info(parent).keys) {
		i := slices.IndexFunc(list, func(e *core.Item) bool {
			r := info(e).row
			return r.lo <= k.lo && k.hi <= r.hi
		})
		if i >= 0 {
			end := s.spaces(s.spaces(k.hi) + 1)
			return list[i], s[info(list[i]).row.lo:end:end], true
		}
	}
	return nil, nil, false
}

// addSection adds a header for the parent of the new pair. A header in an array
// of tables refers to its last element, so put the section at the end of the
// regions of scope. Without such an element, put it before the foot of the root.
func (s source) addSection(root, scope *core.Item, path []any, pair []byte) []patch {
	at, foot := s.tail(root), false
	if scope != root {
		at, foot = s.regionEnd(scope)
	}
	nl := s.newline(max(0, at-1))
	var text []byte
	if foot {
		text = []byte(nl)
	}
	text = append(text, '[')
	dot := false
	for _, part := range path[:len(path)-1] {
		if k, ok := part.(string); ok {
			if dot {
				text = append(text, '.')
			}
			text = append(text, keyText(k, 0)...)
			dot = true
		}
	}
	text = slices.Concat(text, []byte("]"+nl), pair)
	return []patch{s.addLines(at, text, nl)}
}

// regionEnd returns the end of the last region of n. The result tells if a foot
// comment ends that region.
func (s source) regionEnd(n *core.Item) (int, bool) {
	at, footEnd := 0, 0
	rows(n, func(r *core.Item) {
		at = max(at, s.after(info(r).row.hi))
		if info(r).owner == nil {
			if foot, _ := s.foot(nil, r); foot.hi > foot.lo {
				footEnd = max(footEnd, foot.hi)
			}
		}
	})
	if footEnd > at {
		return footEnd, true
	}
	return at, false
}

func (s source) afterHeader(n *core.Item) int {
	if r := info(n).row; r.hi > 0 {
		return s.after(r.hi)
	}
	return 0
}

func (s source) replaceGroup(root, n *core.Item, path []any, value any) ([]byte, error) {
	if m, ok := value.(map[string]any); ok && info(n).row.hi != 0 {
		return s.replaceBody(n, m)
	}
	if _, ok := path[len(path)-1].(int); ok {
		return nil, intact.ErrTypeMismatch
	}
	text, err := render(nil, value, 0)
	if err != nil {
		return nil, err
	}
	edits := s.remove(n)
	if s.replaceDotted(n, edits, text) {
		return s.apply(edits)
	}
	return s.apply(append(edits, s.addPair(root, path, text)...))
}

// replaceBody keeps the header of n and its comments, and replaces all its members.
func (s source) replaceBody(n *core.Item, values map[string]any) ([]byte, error) {
	h := info(n).row
	nl := s.newline(h.hi)
	body, err := fields(nil, values, nl)
	if err != nil {
		return nil, err
	}
	var edits []patch
	for _, child := range n.Children {
		edits = append(edits, s.remove(child)...)
	}
	if len(body) > 0 {
		edits = append(edits, s.addLines(s.after(h.hi), body, nl))
	}
	return s.apply(edits)
}

// An implicit table inside an inline table has no header. Replace its first
// dotted assignment in place, retaining the existing separators. The result
// tells if the deletion that covers that key was changed in edits.
func (s source) replaceDotted(n *core.Item, edits []patch, text []byte) bool {
	keys := info(n).keys
	if len(keys) == 0 {
		return false
	}
	k := keys[0]
	var first *core.Item
	rows(n, func(r *core.Item) {
		if row := info(r).row; row.lo <= k.lo && k.hi <= row.hi {
			first = r
		}
	})
	if first == nil || first.Start < 0 {
		return false
	}
	for i, e := range edits {
		if e.lo <= k.lo && k.hi <= e.hi {
			sep := []byte(s[info(first).keys[0].hi:first.Start])
			edits[i] = patch{span{k.hi, first.End}, slices.Concat(sep, text)}
			return true
		}
	}
	return false
}

func (s source) insertTable(n *core.Item, index int, value any) ([]byte, error) {
	values, ok := value.(map[string]any)
	if !ok {
		return nil, intact.ErrTypeMismatch
	}
	list := n.Children
	ref := list[min(index, len(list)-1)]
	h := info(ref).row
	nl := s.newline(h.lo)
	text := slices.Clone(s[s.line(h.lo):h.hi])
	if len(values) != 0 {
		var err error
		text, err = fields(append(text, nl...), values, nl)
		if err != nil {
			return nil, err
		}
	}
	at := s.head(info(ref)).lo
	if index == len(list) {
		var foot bool
		if at, foot = s.regionEnd(ref); foot {
			text = slices.Concat([]byte(nl), text)
		}
	}
	return s.apply([]patch{s.addLines(at, text, nl)})
}
