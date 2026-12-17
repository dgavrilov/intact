package yaml

import (
	"bytes"
	"slices"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

func editCollection(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	parent := c.Parent
	if c.Op == core.OpInsert && c.Target != nil {
		parent = c.Target
	}
	flow := siteOf(parent).flow
	n := len(parent.Children)
	// A single pair inside a flow sequence can omit its braces. Its
	// apparent end belongs to the sequence, not to the mapping.
	if flow && parent.Kind == intact.Object && n == 1 {
		if parent.Children[0].End >= parent.End || src[parent.End-1] != '}' {
			return nil, intact.ErrUnsupported
		}
	}
	if c.Op == core.OpDelete {
		if flow {
			return deleteFlow(src, parent, c.Target)
		}
		return deleteBlock(src, parent, c.Target)
	}

	index := c.Index
	var prefix []byte
	if parent.Kind == intact.Object {
		index = n
		sep, style := memberSeparator(src, parent)
		var err error
		prefix, err = appendYAML(nil, c.Path[len(c.Path)-1], style)
		if err != nil {
			return nil, err
		}
		prefix = append(prefix, sep...)
	} else if !flow {
		prefix = []byte("- ")
	}
	if !flow {
		return insertBlock(src, root, parent, index, prefix, c.Value)
	}
	entry, err := appendYAML(prefix, c.Value, 0)
	if err != nil {
		return nil, err
	}
	return insertFlow(src, root, parent, index, entry), nil
}

// Reuse the last simple key's separator, never its tags or comments.
// A flow key with no space after the colon must be quoted.
func memberSeparator(src []byte, parent *core.Item) ([]byte, byte) {
	n := len(parent.Children)
	if n == 0 {
		return []byte(": "), 0
	}
	last := parent.Children[n-1]
	gap := src[siteOf(last).key.End:last.Start]
	if !bytes.Equal(bytes.Trim(gap, " \t"), []byte(":")) {
		return []byte(": "), 0
	}
	if gap[len(gap)-1] != ':' {
		return gap, 0
	}
	if siteOf(parent).flow {
		return gap, '"'
	}
	return []byte(": "), 0
}

// A compact block starts on the line of an outer dash. On subsequent
// lines the dash and its padding count towards the indentation.
func blockIndentation(src []byte, item *core.Item) []byte {
	at := siteOf(item).entry
	prefix := src[lineStart(src, at):at]
	if len(bytes.Trim(prefix, " ")) != 0 {
		return bytes.Repeat([]byte{' '}, len(prefix))
	}
	return prefix
}

func deleteBlock(src []byte, parent, child *core.Item) ([]byte, error) {
	from, to := child.From, child.To
	compact := from != lineStart(src, from)
	if compact && !bytes.HasSuffix(bytes.TrimRight(src[:from], " \t"), []byte("-")) {
		return nil, intact.ErrUnsupported
	}
	if len(parent.Children) > 1 {
		if compact {
			// Leave the outer dash on its own line. The next sibling owns
			// its indentation, and possibly a head comment as well.
			from = len(bytes.TrimRight(src[:from], " \t"))
			to = breakStart(src, to)
		}
		return core.Splice(src, from, to, nil), nil
	}

	var empty []byte
	if !compact {
		empty = append(empty, blockIndentation(src, child)...)
	}
	if parent.Kind == intact.Array {
		// An indentless sequence is legal after a key, but [] is not.
		site := siteOf(parent)
		if site.key.End != 0 && len(empty) == site.entry-lineStart(src, site.entry) {
			empty = append(empty, ' ', ' ')
		}
		empty = append(empty, '[', ']')
	} else {
		empty = append(empty, '{', '}')
	}
	return core.Splice(src, from, breakStart(src, to), empty), nil
}

func insertBlock(src []byte, root, parent *core.Item, index int, prefix []byte, value any) ([]byte, error) {
	children := parent.Children
	ref := children[min(index, len(children)-1)]
	indent := blockIndentation(src, ref)
	at := ref.From
	eol := localBreak(src, at)
	before, after := indent, eol
	if index == len(children) {
		at = ref.To
		if end := breakStart(src, at); end < at {
			eol = src[end:at]
			after = eol
		} else if at == len(src) {
			eol = localBreak(src, at)
			before = append(slices.Clip(eol), indent...)
			after = nil
		} else {
			return nil, intact.ErrUnsupported
		}
	} else if at != lineStart(src, at) {
		// Insert before the first dash of a compact nested sequence.
		before = nil
		after = append(slices.Clip(eol), indent...)
	}
	text := append(slices.Clip(before), prefix...)
	var err error
	switch value.(type) {
	case []any, map[string]any:
		text = bytes.TrimRight(text, " \t")
		step := indentStep(src, root, parent)
		text, err = appendBlockYAML(text, value, deeperIndent(indent, step), eol, step)
	default:
		text, err = appendYAML(text, value, 0)
	}
	if err != nil {
		return nil, err
	}
	return core.Splice(src, at, at, append(text, after...)), nil
}

// defaultStep is the indentation step when the document shows none.
const defaultStep = 2

func deeperIndent(indent []byte, step int) []byte {
	out := slices.Clip(indent)
	for range step {
		out = append(out, ' ')
	}
	return out
}

// indentStep finds the indentation step in item, then in the whole document.
func indentStep(src []byte, root, item *core.Item) int {
	if step := nestedStep(src, item); step > 0 {
		return step
	}
	if step := nestedStep(src, root); step > 0 {
		return step
	}
	return defaultStep
}

// nestedStep finds the indentation step of the first nested block collection
// in item, item itself included. It returns 0 when there is none.
func nestedStep(src []byte, item *core.Item) int {
	site := siteOf(item)
	if site.flow || site.alias != nil || len(item.Children) == 0 {
		return 0
	}
	at, child := site.entry, siteOf(item.Children[0]).entry
	if step := (child - lineStart(src, child)) - (at - lineStart(src, at)); step > 0 && child > at {
		return step
	}
	for _, c := range item.Children {
		if step := nestedStep(src, c); step > 0 {
			return step
		}
	}
	return 0
}

// Only whitespace, comments and a possible comma occur in this gap.
func flowComma(src []byte, from, to int) int {
	for from < to {
		switch src[from] {
		case ',':
			return from
		case '#':
			from = lineEnd(src, from)
		default:
			from++
		}
	}
	return -1
}

func deleteFlow(src []byte, parent, child *core.Item) ([]byte, error) {
	children := parent.Children
	i := slices.Index(children, child)
	last := i == len(children)-1
	limit := parent.End - 1
	if !last {
		limit = children[i+1].From
	}
	from, to := child.From, child.To
	comma := flowComma(src, child.End, limit)
	if to > limit || !last && comma < 0 {
		return nil, intact.ErrUnsupported
	}
	if comma >= to {
		if len(bytes.TrimSpace(src[to:comma])) != 0 {
			return nil, intact.ErrUnsupported
		}
		to = comma + 1
		end := lineEnd(src[:limit], to)
		if end < limit && len(bytes.TrimSpace(src[to:end])) == 0 {
			to = afterLine(src, end)
		} else if !last {
			to = limit - len(bytes.TrimLeft(src[to:limit], " \t"))
		}
	}
	if from != lineStart(src, from) {
		to = breakStart(src, to)
	} else if !last && to == limit && lineStart(src, limit) < limit {
		// The next item shares this line and needs its indentation.
		return core.Splice(src, from, to, blockIndentation(src, child)), nil
	}
	if !last || i == 0 {
		return core.Splice(src, from, to, nil), nil
	}
	prev := flowComma(src, children[i-1].End, from)
	if prev < 0 {
		return nil, intact.ErrUnsupported
	}
	if len(bytes.Trim(src[prev+1:from], " \t")) == 0 {
		from = prev + 1
	}
	if comma < 0 {
		// Drop the preceding comma, not the comment after it.
		return core.Splice(src, prev, to, src[prev+1:from]), nil
	}
	return core.Splice(src, from, to, nil), nil
}

func flowSpace(src []byte, children []*core.Item, index int) []byte {
	if len(children) >= 2 {
		i := min(max(index, 1), len(children)-1)
		at := siteOf(children[i]).entry
		end := len(bytes.TrimRight(src[:at], " \t"))
		if end > 0 && src[end-1] == ',' {
			return src[end:at]
		}
	}
	return []byte{' '}
}

func insertFlow(src []byte, root, parent *core.Item, index int, entry []byte) []byte {
	children := parent.Children
	if len(children) == 0 {
		return fillFlow(src, root, parent, entry)
	}
	if index == len(children) {
		return appendFlow(src, parent, entry)
	}
	child := children[index]
	at := child.From
	if at == lineStart(src, at) {
		indent := blockIndentation(src, child)
		text := append(slices.Clip(indent), entry...)
		text = append(text, ',')
		return core.Splice(src, at, at, append(text, localBreak(src, at)...))
	}
	entry = append(entry, ',')
	entry = append(entry, flowSpace(src, children, index)...)
	return core.Splice(src, at, at, entry)
}

func fillFlow(src []byte, root, parent *core.Item, entry []byte) []byte {
	at := parent.End - 1
	start := len(bytes.TrimRight(src[:at], " \t"))
	if start != lineStart(src, at) {
		return core.Splice(src, start, start, append(src[start:at:at], entry...))
	}
	text := deeperIndent(src[start:at], indentStep(src, root, parent))
	text = append(text, entry...)
	return core.Splice(src, start, start, append(text, localBreak(src, breakStart(src, start))...))
}

func appendFlow(src []byte, parent *core.Item, entry []byte) []byte {
	children := parent.Children
	last := children[len(children)-1]
	limit := parent.End - 1
	comma := flowComma(src, last.End, limit)
	at := max(last.End, comma+1)
	var text []byte
	if comma < 0 {
		text = append(text, ',')
	}
	end := lineEnd(src[:limit], at)
	if end < limit || last.From == lineStart(src, last.From) {
		// Write the comma before the last item's comment, then start a
		// fresh line without moving the collection's closing delimiter.
		if end < limit {
			at = end
		}
		text = append(text, src[last.End:at]...)
		text = append(text, localBreak(src, at)...)
		pos := siteOf(last).entry
		prefix := src[lineStart(src, pos):pos]
		indent := prefix[:len(prefix)-len(bytes.TrimLeft(prefix, " \t"))]
		text = append(text, indent...)
		if len(indent) != len(prefix) {
			text = append(text, ' ', ' ')
		}
	} else {
		text = append(text, src[last.End:at]...)
		text = append(text, flowSpace(src, children, len(children))...)
	}
	text = append(text, entry...)
	if comma >= 0 {
		text = append(text, ',')
	}
	return core.Splice(src, last.End, at, text)
}
