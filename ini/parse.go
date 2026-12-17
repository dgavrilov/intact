package ini

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

type backend struct{}

// Offsets refer to the unmodified UTF-8 revision. next includes the line break.
type row struct{ start, end, next int }
type layout struct {
	row
	head, foot       []row
	keyStart, keyEnd int
	comment          int
	last             int
}

func (l *layout) first() int {
	if len(l.head) > 0 {
		return l.head[0].start
	}
	return l.start
}
func (l *layout) limit() int {
	if len(l.foot) > 0 {
		return l.foot[len(l.foot)-1].next
	}
	return l.last
}
func layoutOf(x *core.Item) *layout { return x.Meta.(*layout) }
func space(b byte) bool             { return b == ' ' || b == '\t' }
func marker(b byte) bool            { return b == ';' || b == '#' }
func skip(b []byte, i, end int) int {
	for i < end && space(b[i]) {
		i++
	}
	return i
}
func trim(b []byte, start, end int) int {
	for end > start && space(b[end-1]) {
		end--
	}
	return end
}
func object(l *layout) *core.Item {
	return &core.Item{Kind: intact.Object, Start: -1, End: -1, Meta: l}
}
func validKey(key string, section bool) bool {
	if key == "" || strings.Trim(key, " \t") != key || strings.ContainsAny(key, "\x00\r\n") {
		return false
	}
	if section {
		return !strings.ContainsAny(key, "[]")
	}
	return !marker(key[0]) && key[0] != '[' && !strings.ContainsAny(key, "=:")
}

// A comment marker inside a bare value needs preceding whitespace. Paths ending
// in a backslash do not continue on the next line. Double a quote to escape it.
func parseValue(b []byte, from int, l *layout) (*core.Item, error) {
	start := skip(b, from, l.end)
	if start < l.end && (b[start] == '\'' || b[start] == '"') {
		return parseQuoted(b, start, l)
	}
	end := l.end
	for i := start; i < end; i++ {
		if marker(b[i]) && i > from && space(b[i-1]) {
			l.comment = i
			end = i
			break
		}
	}
	end = trim(b, start, end)
	return &core.Item{Kind: intact.String, Start: start, End: end, Scalar: string(b[start:end]), Meta: l}, nil
}

func parseQuoted(b []byte, start int, l *layout) (*core.Item, error) {
	q := b[start]
	i := closingQuote(b, start, l.end)
	if i == l.end {
		return nil, fmt.Errorf("unclosed quoted value")
	}
	if !tailComment(b, i+1, l) {
		return nil, fmt.Errorf("unexpected text after quote")
	}
	value := strings.ReplaceAll(string(b[start+1:i]), string([]byte{q, q}), string(q))
	return &core.Item{Kind: intact.String, Start: start, End: i + 1, Scalar: value, Meta: l}, nil
}

// closingQuote returns end if the quote at start does not close.
func closingQuote(b []byte, start, end int) int {
	q := b[start]
	for i := start + 1; i < end; i++ {
		if b[i] != q {
			continue
		}
		if i+1 < end && b[i+1] == q {
			i++
			continue
		}
		return i
	}
	return end
}

// tailComment records a comment that starts after from. It returns false for other text.
func tailComment(b []byte, from int, l *layout) bool {
	tail := skip(b, from, l.end)
	if tail == l.end {
		return true
	}
	if !marker(b[tail]) {
		return false
	}
	l.comment = tail
	return true
}

func nextRow(b []byte, pos int) row {
	r := row{start: pos, end: len(b), next: len(b)}
	if i := bytes.IndexByte(b[pos:], '\n'); i >= 0 {
		r.end = pos + i
		r.next = r.end + 1
		if r.end > pos && b[r.end-1] == '\r' {
			r.end--
		}
	}
	return r
}

// Root keys and section names share one set, so a key and a section cannot have the same name.
type parser struct {
	b             []byte
	root, section *core.Item
	names, seen   map[string]bool
	pending       []row
}

func (backend) Parse(b []byte) (*core.Item, error) {
	if bytes.IndexByte(b, 0) >= 0 {
		return nil, fmt.Errorf("NUL in INI")
	}
	root := object(&layout{comment: -1})
	root.Start = 0
	root.End = len(b)
	names := make(map[string]bool)
	p := parser{b: b, root: root, section: root, names: names, seen: names}
	for pos, num := 0, 1; pos < len(b); num++ {
		r := nextRow(b, pos)
		pos = r.next
		if err := p.line(r); err != nil {
			return nil, fmt.Errorf("line %d: %w", num, err)
		}
	}
	// A keyless root without sections has its foot at the end of the source.
	if p.section == root && len(root.Keys) == 0 {
		layoutOf(root).foot = p.pending
	}
	p.closeBlock()
	root.From, root.To = 0, len(b)
	setExtents(root)
	return root, nil
}

// setExtents sets each entry from its head comment to the end of its last line,
// with the foot of a section.
func setExtents(x *core.Item) {
	for _, child := range x.Children {
		l := layoutOf(child)
		child.From, child.To = l.first(), l.next
		if child.Kind == intact.Object {
			child.To = l.limit()
			setExtents(child)
		}
	}
}

// A comment block directly after the last key of a container is its foot.
// A block after a blank line is detached and stays with no owner.
// A root without keys has no such position.
func (p *parser) closeBlock() {
	owner := p.section != p.root || len(p.root.Keys) > 0
	if owner && len(p.pending) > 0 && p.pending[0].start == layoutOf(p.section).last {
		layoutOf(p.section).foot = p.pending
	}
	p.pending = nil
}

func (p *parser) line(r row) error {
	if bytes.IndexByte(p.b[r.start:r.end], '\r') >= 0 {
		return fmt.Errorf("unexpected CR")
	}
	first := skip(p.b, r.start, r.end)
	if first == r.end {
		p.closeBlock()
		return nil
	}
	if marker(p.b[first]) {
		p.pending = append(p.pending, r)
		return nil
	}
	l := &layout{row: r, last: r.next, head: p.pending, comment: -1}
	p.pending = nil
	if p.b[first] == '[' {
		return p.addSection(first, l)
	}
	return p.addKey(first, l)
}

func (p *parser) addSection(first int, l *layout) error {
	b := p.b
	end := bytes.IndexByte(b[first:l.end], ']')
	if end < 0 {
		return fmt.Errorf("missing ]")
	}
	end += first
	l.keyStart = skip(b, first+1, end)
	l.keyEnd = trim(b, l.keyStart, end)
	name := string(b[l.keyStart:l.keyEnd])
	if !validKey(name, true) || p.names[name] {
		return fmt.Errorf("invalid or duplicate section %q", name)
	}
	if !tailComment(b, end+1, l) {
		return fmt.Errorf("invalid section tail")
	}
	p.names[name] = true
	p.seen = make(map[string]bool)
	p.section = object(l)
	p.root.Keys = append(p.root.Keys, name)
	p.root.Children = append(p.root.Children, p.section)
	return nil
}

func (p *parser) addKey(first int, l *layout) error {
	b := p.b
	delim := bytes.IndexAny(b[first:l.end], "=:")
	if delim < 0 {
		return fmt.Errorf("missing delimiter")
	}
	delim += first
	l.keyStart = first
	l.keyEnd = trim(b, first, delim)
	name := string(b[first:l.keyEnd])
	if !validKey(name, false) || p.seen[name] {
		return fmt.Errorf("invalid or duplicate key %q", name)
	}
	x, err := parseValue(b, delim+1, l)
	if err != nil {
		return err
	}
	p.seen[name] = true
	p.section.Keys = append(p.section.Keys, name)
	p.section.Children = append(p.section.Children, x)
	layoutOf(p.section).last = l.next
	layoutOf(p.section).foot = nil
	return nil
}
