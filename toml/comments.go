package toml

import (
	"bytes"
	"slices"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

func (s source) head(m *layout) span {
	return s.leading(m.row.lo, m.previous)
}

func (s source) leading(start, lower int) span {
	// A preceding token on the same line precludes a head comment.
	line := lower + s[lower:start].line(start-lower)
	if line == lower && lower > 0 && s[lower-1] != '\n' || s.spaces(line) != start {
		return span{start, start}
	}
	first := line
	for first > 0 {
		prev := s.line(first - 1)
		if prev < lower || s[s.spaces(prev)] != '#' {
			break
		}
		first = prev
	}
	return span{first, line}
}

func (s source) foot(root, n *core.Item) (span, bool) {
	if inline(n) {
		if n.Kind != intact.Array && n.Kind != intact.Object {
			return span{}, false
		}
		closePos := n.End - 1
		lower := n.Start + 1
		if list := entries(n); len(list) != 0 {
			lower = list[len(list)-1].End
		}
		return s.leading(closePos, lower), s.spaces(s.line(closePos)) == closePos
	}
	m := info(n)
	if n == root {
		return s.rootFoot(s.tail(root)), true
	}
	if m.row.hi == 0 {
		return span{}, false
	}
	start := s.afterHeader(n)
	if len(m.entries) > 0 {
		start = s.after(m.entries[len(m.entries)-1].End)
	}
	end := start
	for end < len(s) {
		at := s.spaces(end)
		if at == len(s) || s[at] != '#' {
			break
		}
		end = s.after(at)
	}
	// Immediately preceding a header, this is its head, not our foot.
	if at := s.spaces(end); at < len(s) && s[at] == '[' {
		end = start
	}
	// After the last expression, the comments are the foot of the root.
	if s.trivia(start) == len(s) {
		return span{}, false
	}
	return span{start, end}, true
}

// tail returns the start of the line after the last expression.
func (s source) tail(root *core.Item) int {
	if last := info(root).previous; last > 0 {
		return s.after(last)
	}
	return 0
}

// rootFoot returns the last comment block after start. Blank lines can follow it.
func (s source) rootFoot(start int) span {
	r := span{start, start}
	for i := start; i < len(s); i = s.after(i) {
		at := s.spaces(i)
		if at == len(s) || s[at] != '#' {
			continue
		}
		if r.hi != i {
			r.lo = i
		}
		r.hi = s.after(at)
	}
	return r
}

func (s source) commentLines(r span) []string {
	var lines []string
	for i := r.lo; i < r.hi; i = s.after(i) {
		marker := s.spaces(i)
		lines = append(lines, string(bytes.Trim(s[marker+1:s.lineEnd(marker)], " \t")))
	}
	return lines
}

func (s source) lineComment(m *layout) (span, bool) {
	if m.row.hi == 0 {
		return span{}, false
	}
	start := m.row.hi
	if m.comma != 0 && s.spaces(start) == m.comma {
		start = m.comma + 1
	}
	at := s.spaces(start)
	if at < len(s) && s[at] == '#' {
		return span{start, s.lineEnd(at)}, true
	}
	return span{start, start}, at == len(s) || s[at] == '\r' || s[at] == '\n'
}

func (backend) HasLineComment(src []byte, n *core.Item) bool {
	r, _ := source(src).lineComment(info(n))
	return r.hi > r.lo
}

func (backend) Comments(src []byte, root *core.Item, _ []any, n *core.Item) (intact.Comments, error) {
	s := source(src)
	var c intact.Comments
	m := info(n)
	if m.row.hi != 0 {
		c.Head = s.commentLines(s.head(m))
		if r, ok := s.lineComment(m); ok && r.hi > r.lo {
			c.Line = string(bytes.Trim(s[s.spaces(r.lo)+1:r.hi], " \t"))
		}
	}
	if r, ok := s.foot(root, n); ok {
		c.Foot = s.commentLines(r)
	}
	return c, nil
}

// Keep the marker, its padding, the trailing whitespace and each original EOL.
func (s source) commentBody(dst []byte, r span, body string) []byte {
	marker := s.spaces(r.lo)
	start := s.spaces(marker + 1)
	end := r.hi
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	dst = append(dst, s[r.lo:start]...)
	dst = append(dst, body...)
	return append(dst, s[end:r.hi]...)
}

func (s source) block(r span, lines []string, indent []byte) patch {
	nl := s.newline(r.lo)
	pos := r.lo
	var text []byte
	if pos > 0 && s[pos-1] != '\n' && len(lines) > 0 {
		text = append(text, nl...)
	}
	for i, line := range lines {
		eol := nl
		if pos < r.hi {
			end := s.lineEnd(pos)
			text = s.commentBody(text, span{pos, end}, line)
			pos = s.after(end)
			if pos != end {
				eol = string(s[end:pos])
			}
		} else {
			text = append(text, indent...)
			text = append(text, "# "...)
			text = append(text, line...)
		}
		if i+1 < len(lines) || r.hi < len(s) || len(s) > 0 && s[len(s)-1] == '\n' {
			text = append(text, eol...)
		}
	}
	return patch{r, text}
}

func (s source) changeComments(root *core.Item, change *core.Change) ([]byte, error) {
	n, next := change.Target, &change.Comments
	old, err := (backend{}).Comments(s, root, nil, n)
	if err != nil {
		return nil, err
	}
	m := info(n)
	var edits []patch
	if !slices.Equal(old.Head, next.Head) {
		e, ok := s.headEdit(m, next.Head)
		if !ok {
			return nil, intact.ErrUnsupported
		}
		edits = append(edits, e)
	}
	if change.ClearLine || old.Line != next.Line {
		e, ok := s.lineEdit(m, next.Line)
		if !ok {
			return nil, intact.ErrUnsupported
		}
		edits = append(edits, e)
	}
	if !slices.Equal(old.Foot, next.Foot) {
		e, ok := s.footEdit(root, n, next.Foot)
		if !ok {
			return nil, intact.ErrUnsupported
		}
		edits = append(edits, e)
	}
	return s.apply(edits)
}

func (s source) headEdit(m *layout, lines []string) (patch, bool) {
	if m.row.hi == 0 || s.spaces(s.line(m.row.lo)) != m.row.lo {
		return patch{}, false
	}
	r := s.head(m)
	return s.block(r, lines, s[r.hi:m.row.lo]), true
}

func (s source) lineEdit(m *layout, line string) (patch, bool) {
	r, ok := s.lineComment(m)
	switch {
	case !ok:
		return patch{}, false
	case line == "":
		return patch{r, nil}, true
	case r.hi > r.lo:
		return patch{r, s.commentBody(nil, r, line)}, true
	default:
		return patch{r, []byte(" # " + line)}, true
	}
}

func (s source) footEdit(root, n *core.Item, lines []string) (patch, bool) {
	r, ok := s.foot(root, n)
	if !ok {
		return patch{}, false
	}
	if inline(n) {
		indent := slices.Concat([]byte(s[r.hi:n.End-1]), []byte("  "))
		return s.block(r, lines, indent), true
	}
	e := s.block(r, lines, nil)
	// Keep the following content on its own line.
	if len(e.text) > 0 && r.hi < len(s) && len(bytes.TrimSpace(s[r.hi:s.after(r.hi)])) > 0 {
		e.text = append(e.text, s.newline(r.hi)...)
	}
	return e, true
}
