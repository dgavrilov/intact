package ini

import (
	"slices"
	"strings"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// For a blank comment all padding belongs to the marker.
func commentSpan(src []byte, mark, end int) (int, int) {
	start := skip(src, mark+1, end)
	return start, trim(src, start, end)
}

func bodies(src []byte, rows []row) []string {
	if len(rows) == 0 {
		return nil
	}
	lines := make([]string, len(rows))
	for i, r := range rows {
		start, end := commentSpan(src, skip(src, r.start, r.end), r.end)
		lines[i] = string(src[start:end])
	}
	return lines
}

func readComments(src []byte, l *layout) intact.Comments {
	c := intact.Comments{Head: bodies(src, l.head), Foot: bodies(src, l.foot)}
	if l.comment >= 0 {
		start, end := commentSpan(src, l.comment, l.end)
		c.Line = string(src[start:end])
	}
	return c
}

func (backend) Comments(src []byte, _ *core.Item, _ []any, x *core.Item) (intact.Comments, error) {
	return readComments(src, layoutOf(x)), nil
}

func (backend) HasLineComment(_ []byte, n *core.Item) bool {
	return layoutOf(n).comment >= 0
}

func block(src []byte, rows []row, lines []string, indent, eol string, final bool) string {
	var out strings.Builder
	for i, text := range lines {
		sep := eol
		var suffix []byte
		if len(rows) == 0 {
			out.WriteString(indent)
			out.WriteString("; ")
		} else {
			r := rows[min(i, len(rows)-1)]
			start, end := commentSpan(src, skip(src, r.start, r.end), r.end)
			out.Write(src[r.start:start])
			if i < len(rows) {
				suffix = src[end:r.end]
			}
			sep = ending(src, r)
		}
		out.WriteString(text)
		out.Write(suffix)
		if final || i < len(lines)-1 {
			out.WriteString(sep)
		}
	}
	return out.String()
}

func changeComments(src []byte, root *core.Item, change *core.Change) ([]byte, error) {
	x, c := change.Target, &change.Comments
	l := layoutOf(x)
	old := readComments(src, l)
	eol := ending(src, l.row)
	indent := string(src[l.start:skip(src, l.start, l.end)])
	if x == root && (len(c.Head) > 0 || c.Line != "") {
		return nil, intact.ErrUnsupported
	}
	// Change the foot, line, and head in this order so that earlier offsets stay valid.
	if !slices.Equal(c.Foot, old.Foot) {
		if x.Kind != intact.Object {
			return nil, intact.ErrUnsupported
		}
		var err error
		if src, err = setFoot(src, root, x, c.Foot, indent, eol); err != nil {
			return nil, err
		}
	}
	if change.ClearLine || c.Line != old.Line {
		src = setLine(src, l, c.Line)
	}
	if !slices.Equal(c.Head, old.Head) {
		text := block(src, l.head, c.Head, indent, eol, true)
		src = core.Splice(src, l.first(), l.start, []byte(text))
	}
	return src, nil
}

// A new foot goes after the last key of the container. A blank line must
// separate it from a following line, else it reads as the head of the next section.
// A root without keys gets a foot only at the end of a source without sections.
func setFoot(src []byte, root, x *core.Item, lines []string, indent, eol string) ([]byte, error) {
	l := layoutOf(x)
	if len(l.foot) > 0 {
		end := l.limit()
		text := block(src, l.foot, lines, indent, eol, src[end-1] == '\n')
		return core.Splice(src, l.foot[0].start, end, []byte(text)), nil
	}
	start := l.last
	if x == root && (len(x.Keys) == 0 || x.Children[0].Kind == intact.Object) {
		if len(x.Keys) > 0 {
			return nil, intact.ErrUnsupported
		}
		start = len(src)
	}
	if start == len(src) {
		text := block(src, nil, lines, indent, eol, start > 0 && src[start-1] == '\n')
		if start > 0 && src[start-1] != '\n' {
			text = eol + text
		}
		return core.Splice(src, start, start, []byte(text)), nil
	}
	text := block(src, nil, lines, indent, eol, true)
	if r := nextRow(src, start); skip(src, r.start, r.end) != r.end {
		text += eol
	}
	return core.Splice(src, start, start, []byte(text)), nil
}

// An empty text removes the comment and the whitespace before it.
func setLine(src []byte, l *layout, text string) []byte {
	if l.comment < 0 {
		return core.Splice(src, l.end, l.end, []byte(" ; "+text))
	}
	if text == "" {
		return core.Splice(src, trim(src, l.start, l.comment), l.end, nil)
	}
	start, end := commentSpan(src, l.comment, l.end)
	return core.Splice(src, start, end, []byte(text))
}
