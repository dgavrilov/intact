package toml

import (
	"bytes"
	"slices"

	"github.com/dgavrilov/intact/internal/core"
)

func (s source) remove(n *core.Item) []patch {
	var edits []patch
	rows(n, func(r *core.Item) {
		if m := info(r); inline(m.owner) {
			edits = s.removeElement(edits, m)
		} else {
			edits = s.removeRow(edits, r, m)
		}
	})
	return edits
}

// removeRow deletes a header or a pair line together with its head comment.
func (s source) removeRow(edits []patch, r *core.Item, m *layout) []patch {
	edits = append(edits, patch{span{s.head(m).lo, s.after(m.row.hi)}, nil})
	if m.owner != nil {
		return edits
	}
	if foot, ok := s.foot(nil, r); ok && foot.lo < foot.hi {
		edits = append(edits, patch{foot, nil})
	}
	return edits
}

// removeElement deletes an entry of an inline array or table.
func (s source) removeElement(edits []patch, m *layout) []patch {
	del := m.row
	if m.comma != 0 {
		del.hi = m.comma + 1
	}
	line := s.line(del.lo)
	end := s.spaces(del.hi)
	del = s.elementSpan(m, del, line, end)
	if del.lo >= line {
		if h := s.head(m); h.lo < h.hi {
			edits = append(edits, patch{h, nil})
		}
		if s[end] == '#' && del.hi <= end {
			del.hi = s.lineEnd(end)
		}
	}
	return append(edits, patch{del, nil})
}

func (s source) elementSpan(m *layout, del span, line, end int) span {
	switch {
	case s.spaces(line) == del.lo && (s[end] == '#' || s[end] == '\r' || s[end] == '\n'):
		return span{s.head(m).lo, s.after(end)}
	case m.comma != 0:
		if end < m.owner.End-1 {
			del.hi = end
		}
	default:
		// Consume a separator on the same line, never the previous
		// element's comment. Multiline lists allow a trailing comma.
		del.lo = s.commaBefore(del.lo, line)
	}
	return del
}

// commaBefore returns the position of a comma that precedes pos after blanks,
// not before lower. Without such a comma, it returns pos.
func (s source) commaBefore(pos, lower int) int {
	p := pos
	for p > lower && (s[p-1] == ' ' || s[p-1] == '\t') {
		p--
	}
	if p > lower && s[p-1] == ',' {
		return p - 1
	}
	return pos
}

func (s source) insertInline(n *core.Item, index int, text []byte) []patch {
	list := entries(n)
	closePos := n.End - 1
	closeLine := s.line(closePos)
	multiline := closeLine > n.Start && s.spaces(closeLine) == closePos
	sep := []byte(", ")
	if len(list) >= 2 {
		i := max(1, min(index, len(list)-1))
		prev, next := info(list[i-1]), info(list[i])
		if prev.comma == prev.row.hi && s.spaces(prev.comma+1) == next.row.lo {
			sep = s[prev.comma:next.row.lo]
		}
	}
	if index < len(list) {
		at := info(list[index]).row.lo
		line := s.line(at)
		if s.spaces(line) == at {
			nl := s.newline(at)
			text = slices.Concat([]byte(s[line:at]), text, []byte(","+nl))
			at = s.head(info(list[index])).lo
		} else {
			text = append(text, sep...)
		}
		return []patch{{span{at, at}, text}}
	}
	if len(list) == 0 {
		at := n.Start + 1
		if multiline {
			nl := s.newline(n.Start)
			at = s.after(at)
			text = slices.Concat([]byte(s[closeLine:closePos]), []byte("  "), text, []byte(nl))
		} else if closePos > at {
			text = append(text, s[at:closePos]...)
			at = closePos
		}
		return []patch{{span{at, at}, text}}
	}
	last := info(list[len(list)-1])
	end := max(last.row.hi, last.comma+1)
	if !multiline {
		if last.comma == 0 {
			text = slices.Concat(sep, text)
		} else {
			text = slices.Concat(sep[1:], text, []byte(","))
		}
		return []patch{{span{end, end}, text}}
	}
	var edits []patch
	if last.comma == 0 {
		edits = append(edits, patch{span{end, end}, []byte(",")})
	} else {
		text = append(text, ',')
	}
	indent := []byte(s[s.line(last.row.lo):last.row.lo])
	if len(bytes.TrimSpace(indent)) != 0 {
		indent = slices.Concat([]byte(s[closeLine:closePos]), []byte("  "))
	}
	at := s.after(end)
	text = slices.Concat(indent, text, []byte(s.newline(end)))
	return append(edits, patch{span{at, at}, text})
}
