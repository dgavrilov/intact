package ini

import (
	"bytes"
	"maps"
	"slices"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// Edits follow source order. All offsets refer to the original document.
type editor struct {
	src, out []byte
	pos      int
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
	fields, mapping := c.Value.(map[string]any)
	if c.Target != nil {
		if !mapping {
			return nil, intact.ErrTypeMismatch
		}
		if err := w.replace(c.Target, fields, c.Target == root); err != nil {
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

func (w *editor) style(parent *core.Item, index int) fieldStyle {
	if index < 0 {
		return fieldStyle{sep: "=", eol: ending(w.src, layoutOf(parent).row)}
	}
	x := parent.Children[index]
	l := layoutOf(x)
	return fieldStyle{indent: string(w.src[l.start:l.keyStart]), sep: string(w.src[l.keyEnd:x.Start]), eol: ending(w.src, l.row)}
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
	// Separate a trailing comment block from the new header.
	if end := len(w.out) - 1; end >= 0 {
		start := bytes.LastIndexByte(w.out[:end], '\n') + 1
		if i := skip(w.out, start, end); i < end && marker(w.out[i]) {
			w.out = append(w.out, eol...)
		}
	}
	w.out = append(w.out, '[')
	w.out = append(w.out, key...)
	w.out = append(w.out, ']')
	w.endLine(eol)
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if err := w.field(fieldStyle{sep: "=", eol: eol}, name, fields[name]); err != nil {
			return err
		}
	}
	return nil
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

func (w *editor) replace(parent *core.Item, fields map[string]any, root bool) error {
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
		if err := w.replace(section, child, false); err != nil {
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
