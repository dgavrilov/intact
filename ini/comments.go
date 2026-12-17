package ini

import (
	"slices"
	"strings"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

func bodies(src []byte, rows []row) []string {
	var lines []string
	for _, r := range rows {
		start := skip(src, r.start, r.end)
		lines = append(lines, string(src[skip(src, start+1, r.end):r.end]))
	}
	return lines
}
func readComments(src []byte, l *layout) intact.Comments {
	c := intact.Comments{Head: bodies(src, l.head), Foot: bodies(src, l.foot)}
	if l.comment >= 0 {
		c.Line = string(src[skip(src, l.comment+1, l.end):l.end])
	}
	return c
}
func (backend) Comments(src []byte, _ *core.Item, _ []any, x *core.Item) (intact.Comments, error) {
	return readComments(src, layoutOf(x)), nil
}

func block(src []byte, rows []row, lines []string, indent, eol string, final bool) string {
	var out strings.Builder
	for i, text := range lines {
		prefix := indent + "; "
		sep := eol
		if len(rows) > 0 {
			r := rows[min(i, len(rows)-1)]
			mark := skip(src, r.start, r.end)
			prefix = string(src[r.start:skip(src, mark+1, r.end)])
			sep = ending(src, r)
		}
		out.WriteString(prefix)
		out.WriteString(text)
		if final || i < len(lines)-1 {
			out.WriteString(sep)
		}
	}
	return out.String()
}
func changeComments(src []byte, root, x *core.Item, c intact.Comments) ([]byte, error) {
	l := layoutOf(x)
	old := readComments(src, l)
	eol := ending(src, l.row)
	indent := string(src[l.start:l.keyStart])
	if x.Kind == intact.Object {
		indent = ""
	}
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
	if c.Line != old.Line {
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
	start := skip(src, l.comment+1, l.end)
	if text == "" {
		start = trim(src, l.start, l.comment)
	}
	return core.Splice(src, start, l.end, []byte(text))
}
