package ini

import (
	"bytes"
	"maps"
	"slices"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// Edits follow source order. All offsets refer to the original document.
// root is set only for mapping edits.
type editor struct {
	src, out []byte
	pos      int
	root     *core.Item
}

func newEditor(src []byte) editor {
	return editor{src: src, out: make([]byte, 0, len(src))}
}

func (w *editor) copyTo(end int) {
	w.out = append(w.out, w.src[w.pos:end]...)
	w.pos = end
}

func (w *editor) finish() []byte {
	w.copyTo(len(w.src))
	return w.out
}

func (w *editor) removeSection(section *core.Item) {
	w.copyTo(section.From)
	w.pos = layoutOf(section).next
	for _, key := range section.Children {
		// Only gaps between owned entries can contain detached comments.
		if bytes.ContainsAny(w.src[w.pos:key.From], ";#") {
			w.copyTo(key.From)
		}
		w.pos = key.To
	}
	w.pos = section.To
}

func setMapping(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	w := newEditor(src)
	w.root = root
	fields, mapping := c.Value.(map[string]any)
	if c.Target != nil {
		if !mapping {
			return nil, intact.ErrTypeMismatch
		}
		if err := w.replace(c.Target, fields); err != nil {
			return nil, err
		}
		return w.finish(), nil
	}
	key := c.Path[len(c.Path)-1].(string)
	if mapping && c.Parent == root {
		if err := w.section(key, fields); err != nil {
			return nil, err
		}
	} else {
		count := keyCount(c.Parent)
		style := w.style(c.Parent, count-1)
		w.copyTo(w.insertion(c.Parent, count))
		if err := w.field(style, key, c.Value); err != nil {
			return nil, err
		}
	}
	return w.finish(), nil
}

// Root keys precede every section. Sections themselves contain only keys.
func keyCount(parent *core.Item) int {
	for i, child := range parent.Children {
		if child.Kind == intact.Object {
			return i
		}
	}
	return len(parent.Children)
}

func (w *editor) insertion(parent *core.Item, count int) int {
	l := layoutOf(parent)
	if count != 0 || parent.Start < 0 {
		return l.last
	}
	// Keep the detached file banner above the first root key. A section's
	// head and a comment-only document's foot stay below it.
	end := len(w.src)
	if len(parent.Children) > 0 {
		end = parent.Children[0].From
	} else if len(l.foot) > 0 {
		end = l.foot[0].start
	}
	if bytes.ContainsAny(w.src[:end], ";#") {
		return end
	}
	return 0
}

type fieldStyle struct {
	indent, sep, eol string
}

// style copies the key at index. Without one it copies the delimiter of the
// nearest key in the document, and its indentation only from a container of
// the same kind. The line break then comes from the parent. A nil parent is a
// new section after all others; the caller sets its line break.
func (w *editor) style(parent *core.Item, index int) fieldStyle {
	x, sameKind := w.nearest(parent, index)
	s := fieldStyle{sep: "="}
	if index >= 0 {
		s.eol = ending(w.src, layoutOf(x).row)
	} else if parent != nil {
		s.eol = ending(w.src, layoutOf(parent).row)
	}
	if x == nil {
		return s
	}
	l := layoutOf(x)
	s.sep = string(w.src[l.keyEnd:x.Start])
	if sameKind {
		s.indent = string(w.src[l.start:l.keyStart])
	}
	return s
}

// nearest searches the containers in source order: the root keys, then each
// section. Earlier containers give their last key, later ones their first key.
func (w *editor) nearest(parent *core.Item, index int) (*core.Item, bool) {
	if index >= 0 {
		return parent.Children[index], true
	}
	root := w.root
	count := keyCount(root)
	keys := func(i int) []*core.Item {
		if i == 0 {
			return root.Children[:count]
		}
		return root.Children[count+i-1].Children
	}
	total := len(root.Children) - count + 1
	at := total
	if parent == root {
		at = 0
	} else if parent != nil {
		at = slices.Index(root.Children, parent) - count + 1
	}
	if at < total {
		if k := keys(at); len(k) > 0 {
			return k[len(k)-1], true
		}
	}
	for i := at - 1; i >= 0; i-- {
		if k := keys(i); len(k) > 0 {
			return k[len(k)-1], (i == 0) == (at == 0)
		}
	}
	for i := at + 1; i < total; i++ {
		if k := keys(i); len(k) > 0 {
			return k[0], at != 0
		}
	}
	return nil, false
}

func (w *editor) startLine(eol string) {
	if len(w.out) > 0 && w.out[len(w.out)-1] != '\n' {
		w.out = append(w.out, eol...)
	}
}

func (w *editor) endLine(eol string) {
	if w.pos < len(w.src) || len(w.src) > 0 && w.src[len(w.src)-1] == '\n' {
		w.out = append(w.out, eol...)
	}
}

func (w *editor) field(style fieldStyle, key string, v any) error {
	if !validKey(key, false) {
		return intact.ErrInvalidPath
	}
	text, err := render(v, 0)
	if err != nil {
		return err
	}
	w.startLine(style.eol)
	w.out = append(w.out, style.indent...)
	w.out = append(w.out, key...)
	w.out = append(w.out, style.sep...)
	w.out = append(w.out, text...)
	w.endLine(style.eol)
	return nil
}

func (w *editor) section(key string, fields map[string]any) error {
	if !validKey(key, true) {
		return intact.ErrInvalidPath
	}
	w.copyTo(len(w.src))
	eol := ending(w.out, row{start: len(w.out)})
	w.startLine(eol)
	if w.separate() {
		w.out = append(w.out, eol...)
	}
	w.out = append(w.out, '[')
	w.out = append(w.out, key...)
	w.out = append(w.out, ']')
	w.endLine(eol)
	style := w.style(nil, -1)
	style.eol = eol
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if err := w.field(style, name, fields[name]); err != nil {
			return err
		}
	}
	return nil
}

// separate reports whether a new header needs a blank line before it: after a
// trailing comment block, which would else become its head, and where a blank
// line separates the last existing section from a key or section above it.
// A blank line after a file banner alone is not such evidence.
func (w *editor) separate() bool {
	end := len(w.out) - 1
	if end < 0 {
		return false
	}
	start := bytes.LastIndexByte(w.out[:end], '\n') + 1
	if i := skip(w.out, start, end); i == end || w.out[i] == '\r' {
		return false
	} else if marker(w.out[i]) {
		return true
	}
	sections := w.root.Children
	if len(sections) < 2 || sections[len(sections)-1].Kind != intact.Object {
		return false
	}
	first := layoutOf(sections[len(sections)-1]).first()
	if first == 0 {
		return false
	}
	prev := bytes.LastIndexByte(w.src[:first-1], '\n') + 1
	i := skip(w.src, prev, first)
	return i == first || w.src[i] == '\r' || w.src[i] == '\n'
}

func newKeys(parent *core.Item, fields map[string]any) []string {
	// A replacement with no additions needs no index or sorting.
	remaining := len(fields)
	for _, key := range parent.Keys {
		if _, ok := fields[key]; ok {
			remaining--
		}
	}
	if remaining == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(parent.Keys))
	for _, key := range parent.Keys {
		seen[key] = struct{}{}
	}
	keys := make([]string, 0, remaining)
	for key := range fields {
		if _, ok := seen[key]; !ok {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}

func (w *editor) replace(parent *core.Item, fields map[string]any) error {
	root := parent == w.root
	count := keyCount(parent)
	last := -1
	for i, key := range parent.Keys[:count] {
		x := parent.Children[i]
		v, keep := fields[key]
		if !keep {
			w.copyTo(x.From)
			w.pos = x.To
			continue
		}
		last = i
		if v == x.Scalar {
			continue
		}
		text, err := renderValue(w.src, x, v)
		if err != nil {
			return err
		}
		w.copyTo(x.Start)
		w.out = append(w.out, text...)
		w.pos = x.End
	}
	added := newKeys(parent, fields)
	if len(added) > 0 {
		w.copyTo(w.insertion(parent, count))
		style := w.style(parent, last)
		for _, key := range added {
			if _, section := fields[key].(map[string]any); root && section {
				continue
			}
			if err := w.field(style, key, fields[key]); err != nil {
				return err
			}
		}
	}
	if !root {
		return nil
	}
	return w.sections(parent, count, fields, added)
}

func (w *editor) sections(root *core.Item, count int, fields map[string]any, added []string) error {
	for i := count; i < len(root.Keys); i++ {
		section := root.Children[i]
		v, keep := fields[root.Keys[i]]
		if !keep {
			w.removeSection(section)
			continue
		}
		child, ok := v.(map[string]any)
		if !ok {
			return intact.ErrTypeMismatch
		}
		if err := w.replace(section, child); err != nil {
			return err
		}
	}
	for _, key := range added {
		if child, ok := fields[key].(map[string]any); ok {
			if err := w.section(key, child); err != nil {
				return err
			}
		}
	}
	return nil
}
