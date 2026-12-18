package jsonc

import (
	"bytes"
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

type comment struct{ start, end int }

func (c comment) body(src []byte) []byte {
	if c.end == 0 {
		return nil
	}
	end := c.end
	if src[c.start+1] == '*' {
		end -= 2
	}
	return src[c.start+2 : end]
}

func (c comment) text(src []byte) string {
	return string(bytes.TrimSpace(c.body(src)))
}

// Only scan gaps already validated by the parser. Commas and slashes in comment
// text must never be treated as punctuation or the start of another comment.
func nextComment(src []byte, start, end int) comment {
	i := bytes.IndexByte(src[start:end], '/')
	if i < 0 {
		return comment{}
	}
	start += i
	if src[start+1] == '*' {
		return comment{start, start + 4 + bytes.Index(src[start+2:end], []byte("*/"))}
	}
	if i := bytes.IndexByte(src[start:end], '\n'); i >= 0 {
		end = start + i
		if src[end-1] == '\r' {
			end--
		}
	}
	return comment{start, end}
}

func lineComment(src []byte, n *core.Item) comment {
	e := n.Meta.(*entry)
	c := nextComment(src, n.End, e.next)
	// A block between a comma and the next token may describe either sibling.
	if c.end != 0 && e.comma != 0 && c.start > e.comma && src[c.start+1] == '*' &&
		e.next < len(src) && src[e.next] != '}' && src[e.next] != ']' {
		return comment{}
	}
	if c.end != 0 && bytes.IndexByte(src[n.End:c.start], '\n') < 0 {
		return c
	}
	return comment{}
}

func headStart(src []byte, n *core.Item) int {
	e := n.Meta.(*entry)
	pos, start := e.prev, e.start
	own := e.index <= 0
	for {
		c := nextComment(src, pos, e.start)
		end := e.start
		if c.end != 0 {
			end = c.start
		}
		gap := src[pos:end]
		lines := bytes.Count(gap, []byte{'\n'})
		if lines > 1 || bytes.IndexByte(gap, ',') >= 0 {
			start = e.start
		}
		if c.end == 0 {
			return start
		}
		own = own || lines > 0
		if own && start == e.start {
			start = c.start
		}
		own = own || bytes.IndexByte(src[c.start:c.end], '\n') >= 0
		pos = c.end
	}
}

func headComments(src []byte, n *core.Item) []comment {
	e := n.Meta.(*entry)
	pos := n.From
	if e.index < 0 {
		pos = headStart(src, n)
	}
	var head []comment
	for pos < e.start {
		c := nextComment(src, pos, e.start)
		if c.end == 0 {
			break
		}
		head = append(head, c)
		pos = c.end
	}
	return head
}

// extent covers the head, line and foot comments of n and the position of a
// new line comment. The comma stays outside unless a line comment follows it.
func extent(src []byte, n *core.Item) (int, int) {
	to := max(n.End, lineComment(src, n).end, linePos(src, n))
	// A container's internal foot is already inside n.End.
	for end := n.Meta.(*entry).comma; to < end; {
		c := nextComment(src, to, end)
		if c.end == 0 {
			break
		}
		to = c.end
	}
	return headStart(src, n), to
}

func footComments(src []byte, n *core.Item) []comment {
	var foot []comment
	collect := func(pos, end int) {
		for pos < end {
			c := nextComment(src, pos, end)
			if c.end == 0 {
				break
			}
			foot = append(foot, c)
			pos = c.end
		}
	}
	if n.Kind == intact.Object || n.Kind == intact.Array {
		pos := n.Start + 1
		if len(n.Children) > 0 {
			last := n.Children[len(n.Children)-1]
			pos = max(last.End, last.Meta.(*entry).comma+1, lineComment(src, last).end)
		}
		collect(pos, n.End-1)
	}
	e := n.Meta.(*entry)
	end := e.comma
	if e.index < 0 {
		end = len(src)
	}
	collect(max(n.End, lineComment(src, n).end), end)
	return foot
}

func (b backend) HasLineComment(src []byte, n *core.Item) bool {
	return !b.strict && lineComment(src, n).end != 0
}

func (b backend) Comments(src []byte, _ *core.Item, _ []any, n *core.Item) (intact.Comments, error) {
	var result intact.Comments
	if !b.strict {
		for _, c := range headComments(src, n) {
			result.Head = append(result.Head, c.text(src))
		}
		result.Line = lineComment(src, n).text(src)
		for _, c := range footComments(src, n) {
			result.Foot = append(result.Foot, c.text(src))
		}
	}
	return result, nil
}

type patch struct {
	start, end int
	text       string
}

// commentEdit collects patches against one source. It applies them in one pass.
type commentEdit struct {
	src   []byte
	edits []patch
}

func (w *commentEdit) write(start, end int, text string) {
	w.edits = append(w.edits, patch{start, end, text})
}

// Replace only comment bodies where possible, keeping each original marker,
// padding and line ending. Detached comments are outside the patch ranges.
func setComments(src []byte, change *core.Change) ([]byte, error) {
	n, want := change.Target, &change.Comments
	w := &commentEdit{src: src}
	head, foot, line := headComments(src, n), footComments(src, n), lineComment(src, n)
	if err := w.update(head, want.Head, false); err != nil {
		return nil, err
	}
	if err := w.update(foot, want.Foot, false); err != nil {
		return nil, err
	}
	if len(want.Head) > len(head) {
		w.addHead(n, want.Head[len(head):])
	}
	if change.ClearLine || want.Line != line.text(src) {
		if err := w.setLine(n, line, want.Line); err != nil {
			return nil, err
		}
	}
	if len(want.Foot) > len(foot) {
		if err := w.addFoot(n, foot, line, *want); err != nil {
			return nil, err
		}
	}
	return w.apply()
}

// update changes or removes existing comments. It does not add comments.
func (w *commentEdit) update(old []comment, values []string, line bool) error {
	for i, c := range old {
		if i >= len(values) {
			w.removeComment(c, line)
			continue
		}
		if c.text(w.src) == values[i] {
			continue
		}
		if w.src[c.start+1] == '*' && strings.Contains(values[i], "*/") {
			return intact.ErrUnsupported
		}
		body := c.body(w.src)
		// Trim as text() does, so the padding around the old text stays.
		start := c.start + 2 + len(body) - len(bytes.TrimLeftFunc(body, unicode.IsSpace))
		w.write(start, start+len(bytes.TrimSpace(body)), values[i])
	}
	return nil
}

func (w *commentEdit) removeComment(c comment, line bool) {
	start, end := wholeLine(w.src, c.start, c.end)
	if line {
		start = len(bytes.TrimRight(w.src[:start], " \t"))
	} else if start == c.start && end == c.end {
		end = len(w.src) - len(bytes.TrimLeft(w.src[end:], " \t"))
	}
	w.write(start, end, "")
}

func (w *commentEdit) addHead(n *core.Item, values []string) {
	e := n.Meta.(*entry)
	sep := newline(w.src, e.start) + string(indent(w.src, e.start))
	start, prefix := e.start, ""
	if e.index > 0 && bytes.IndexByte(w.src[e.prev:e.start], '\n') < 0 {
		// Do not leave trailing blanks after the previous sibling.
		start = len(bytes.TrimRight(w.src[:e.start], " \t"))
		prefix = sep
	}
	w.write(start, e.start, prefix+"// "+strings.Join(values, sep+"// ")+sep)
}

func (w *commentEdit) setLine(n *core.Item, line comment, value string) error {
	if line.end != 0 {
		var lines []string
		if value != "" {
			lines = []string{value}
		}
		return w.update([]comment{line}, lines, true)
	}
	pos := linePos(w.src, n)
	switch {
	case bytes.HasPrefix(bytes.TrimLeft(w.src[pos:], " \t\r"), []byte("\n")):
		w.write(pos, pos, " // "+value)
	case !strings.Contains(value, "*/"):
		w.write(pos, pos, " /* "+value+" */")
	default:
		return intact.ErrUnsupported
	}
	return nil
}

// linePos puts a new line comment after the comma only when the comma is on
// the same line and the line ends after it.
func linePos(src []byte, n *core.Item) int {
	e := n.Meta.(*entry)
	pos := max(n.End, e.comma+1)
	if bytes.IndexByte(src[n.End:pos], '\n') >= 0 ||
		(e.comma != 0 && !bytes.HasPrefix(bytes.TrimLeft(src[pos:], " \t\r"), []byte("\n"))) {
		return n.End
	}
	return pos
}

func (w *commentEdit) addFoot(n *core.Item, foot []comment, line comment, want intact.Comments) error {
	pos, pad, err := w.footPos(n, foot, line)
	if err != nil {
		return err
	}
	nl := newline(w.src, pos)
	prefix, suffix := nl+pad, nl+string(indent(w.src, n.Meta.(*entry).start))
	if left := lineStart(w.src, pos); len(bytes.TrimSpace(w.src[left:pos])) == 0 {
		pos = left
		prefix, suffix = pad, nl
	} else if pos < len(w.src) && (w.src[pos] == '\n' || w.src[pos] == '\r') {
		suffix = ""
	}
	w.write(pos, pos, prefix+"// "+strings.Join(want.Foot[len(foot):], nl+pad+"// ")+suffix)
	return nil
}

// footPos returns the position and indent for new foot comments.
func (w *commentEdit) footPos(n *core.Item, foot []comment, line comment) (int, string, error) {
	e := n.Meta.(*entry)
	switch {
	case len(foot) > 0:
		last := foot[len(foot)-1]
		return last.end, string(indent(w.src, last.start)), nil
	case e.index < 0:
		// The document foot follows the root value, as in the other formats.
		return max(n.End, line.end), string(indent(w.src, e.start)), nil
	case n.Kind == intact.Array || n.Kind == intact.Object:
		pad := string(indent(w.src, e.start)) + "  "
		if len(n.Children) > 0 {
			pad = string(indent(w.src, n.Children[0].Meta.(*entry).start))
		}
		return n.End - 1, pad, nil
	default:
		// A new foot below a nested scalar would read as the next sibling's head.
		return 0, "", intact.ErrUnsupported
	}
}

func (w *commentEdit) apply() ([]byte, error) {
	if len(w.edits) == 0 {
		return w.src, nil
	}
	slices.SortStableFunc(w.edits, func(a, b patch) int { return cmp.Compare(a.start, b.start) })
	var out bytes.Buffer
	out.Grow(len(w.src))
	pos := 0
	for _, edit := range w.edits {
		if edit.start < pos {
			return nil, intact.ErrUnsupported
		}
		out.Write(w.src[pos:edit.start])
		out.WriteString(edit.text)
		pos = edit.end
	}
	out.Write(w.src[pos:])
	return out.Bytes(), nil
}
