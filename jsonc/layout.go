package jsonc

import (
	"bytes"
	"fmt"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

func lineStart(src []byte, pos int) int {
	return bytes.LastIndexByte(src[:pos], '\n') + 1
}

func indent(src []byte, pos int) []byte {
	line := src[lineStart(src, pos):pos]
	return line[:len(line)-len(bytes.TrimLeft(line, " \t"))]
}

func newline(src []byte, pos int) string {
	i := bytes.IndexByte(src[pos:], '\n')
	if i >= 0 {
		i += pos
	} else {
		i = bytes.LastIndexByte(src[:pos], '\n')
	}
	if i > 0 && src[i-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}

func colon(src []byte, parent *core.Item) []byte {
	if len(parent.Children) > 0 {
		last := parent.Children[len(parent.Children)-1]
		gap := src[last.Meta.(entry).keyEnd:last.Start]
		if !bytes.ContainsAny(gap, "/\r\n") {
			return gap
		}
	}
	if bytes.IndexByte(src[parent.Start:parent.End], '\n') >= 0 {
		return []byte(": ")
	}
	return []byte(":")
}

// indentUnit is the indentation of the first indented line: one tab or the
// spaces of one nesting level. A document without one uses two spaces.
func indentUnit(src []byte) []byte {
	for line := range bytes.Lines(src) {
		body := bytes.TrimLeft(line, " \t")
		if len(body) == len(line) || len(bytes.TrimSpace(body)) == 0 || body[0] == '*' {
			continue
		}
		ws := line[:len(line)-len(body)]
		if ws[0] == '\t' {
			return []byte{'\t'}
		}
		return ws[:len(ws)-len(bytes.TrimLeft(ws, " "))]
	}
	return []byte("  ")
}

// A separator includes the whitespace after a comma, never its comments.
func separator(src []byte, p *core.Item, i int) []byte {
	first := p.Start + 1
	if len(p.Children) == 0 {
		if bytes.IndexByte(src[first:p.End-1], '\n') >= 0 {
			sep := append([]byte(newline(src, first)), indent(src, p.Start)...)
			return append(sep, indentUnit(src)...)
		}
		return nil
	}
	ref := p.Children[min(i, len(p.Children)-1)]
	e := ref.Meta.(entry)
	if bytes.IndexByte(src[e.prev:e.start], '\n') >= 0 {
		return append([]byte(newline(src, e.prev)), indent(src, e.start)...)
	}
	if len(p.Children) > 1 {
		if i == 0 {
			e = p.Children[1].Meta.(entry)
		}
		first = p.Children[e.index-1].Meta.(entry).comma + 1
	}
	gap := src[first:e.start]
	return gap[:len(gap)-len(bytes.TrimLeft(gap, " \t"))]
}

func insert(src []byte, p *core.Item, index int, value []byte) ([]byte, error) {
	sep := separator(src, p, index)
	if index < len(p.Children) {
		n := p.Children[index]
		// A comment between a comma and a value on one line has no owner.
		if len(headComments(src, n)) > 0 && bytes.IndexByte(sep, '\n') < 0 {
			return nil, fmt.Errorf("%w: the head comment of element %d would lose its owner", intact.ErrUnsupported, index)
		}
		pos := headStart(src, n)
		return core.Splice(src, pos, pos, append(append(value, ','), sep...)), nil
	}
	if index == 0 {
		pos := p.Start + 1
		text := append(bytes.Clone(sep), value...)
		if c := nextComment(src, pos, p.End-1); c.end != 0 && bytes.IndexByte(src[pos:c.start], '\n') < 0 {
			text = append(text, newline(src, pos)...)
		}
		return core.Splice(src, pos, pos, text), nil
	}
	return appendLast(src, p, sep, value)
}

// appendLast adds a value after the last child. The comma goes after a
// same-line block comment of the last child, because a block comment after a
// comma and before a value has no owner. A same-line comment that the last
// child does not own would become the line comment of the new value.
func appendLast(src []byte, p *core.Item, sep, value []byte) ([]byte, error) {
	last := p.Children[len(p.Children)-1]
	e := last.Meta.(entry)
	line := lineComment(src, last)
	end := max(last.End, e.comma+1, line.end)
	if c := nextComment(src, end, p.End-1); c.end != 0 && bytes.IndexByte(src[end:c.start], '\n') < 0 {
		return nil, intact.ErrUnsupported
	}
	var text []byte
	switch {
	case line.end != 0 && src[line.start+1] == '*' && line.start > e.comma:
		if e.comma != 0 {
			text = append(text, src[last.End:e.comma]...)
			text = append(text, src[e.comma+1:end]...)
		} else {
			text = append(text, src[last.End:end]...)
		}
		text = append(text, ',')
		if len(sep) == 0 {
			sep = []byte(" ")
		}
	case e.comma == 0:
		text = append(text, ',')
		fallthrough
	default:
		text = append(text, src[last.End:end]...)
		if line.end != 0 && src[line.start+1] == '/' && !bytes.Contains(sep, []byte("\n")) {
			sep = append([]byte(newline(src, end)), indent(src, e.start)...)
		}
	}
	text = append(text, sep...)
	text = append(text, value...)
	if e.comma != 0 {
		text = append(text, ',')
	}
	return core.Splice(src, last.End, end, text), nil
}

// Eat indentation and a line ending only if the removed range occupied the
// entire line. Otherwise the line may still hold a sibling or a delimiter.
func wholeLine(src []byte, start, end int) (int, int) {
	left := lineStart(src, start)
	if len(bytes.TrimSpace(src[left:start])) != 0 {
		return start, end
	}
	right := end + len(src[end:]) - len(bytes.TrimLeft(src[end:], " \t\r"))
	if right < len(src) && src[right] == '\n' {
		return left, right + 1
	}
	return start, end
}

func remove(src []byte, p, n *core.Item) []byte {
	e := n.Meta.(entry)
	start := headStart(src, n)
	last := max(n.End, e.comma+1, lineComment(src, n).end)
	start, end := wholeLine(src, start, last)
	if end == p.End-1 && len(bytes.TrimSpace(src[lineStart(src, start):start])) == 0 {
		start = lineStart(src, start)
	}
	if e.index > 0 && e.index == len(p.Children)-1 {
		prev := p.Children[e.index-1].Meta.(entry).comma
		if len(bytes.Trim(src[prev+1:start], " \t")) == 0 {
			start = prev + 1
		}
		if e.comma == 0 {
			// The preceding comma goes away, but the preceding sibling's
			// inline comment and any detached comments have to stay.
			return core.Splice(src, prev, end, src[prev+1:start])
		}
	} else if e.index+1 < len(p.Children) && end == last {
		end = len(src) - len(bytes.TrimLeft(src[end:], " \t"))
	}
	return core.Splice(src, start, end, nil)
}
