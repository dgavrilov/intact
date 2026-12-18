package ini

import (
	"bytes"
	"fmt"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

const maxStreamBytes = 64 << 20

type backend struct{}

// Root keys and section names share one namespace. Each section has its own keys.
type stream struct {
	b             []byte
	root, section *core.Item
	names, seen   map[string]struct{}
	pending       []row
}

func (backend) Parse(b []byte) (*core.Item, error) {
	if len(b) > maxStreamBytes {
		return nil, fmt.Errorf("%w: INI stream too large", intact.ErrUnsupported)
	}
	root := &core.Item{Kind: intact.Object, End: len(b), To: len(b), Meta: &layout{comment: -1}}
	names := make(map[string]struct{})
	s := stream{b: b, root: root, section: root, names: names, seen: names}
	for pos := 0; pos < len(b); {
		r := nextRow(b, pos)
		if err := s.line(r); err != nil {
			return nil, err
		}
		pos = r.next
	}
	// A keyless root without sections has its foot at the end of the source.
	if len(root.Keys) == 0 {
		layoutOf(root).foot = s.pending
	}
	s.closeBlock()
	s.finishSection()
	return root, nil
}

func (s *stream) at(offset int, message string) error {
	prefix := s.b[:offset]
	line := 1 + bytes.Count(prefix, []byte{'\n'})
	column := 1 + utf8.RuneCount(prefix[bytes.LastIndexByte(prefix, '\n')+1:])
	return fmt.Errorf("INI: line %d, column %d: %s", line, column, message)
}

func (s *stream) line(r row) error {
	if i := bytes.IndexAny(s.b[r.start:r.end], "\x00\r"); i >= 0 {
		if s.b[r.start+i] == 0 {
			return s.at(r.start+i, "unexpected NUL")
		}
		return s.at(r.start+i, "unexpected CR")
	}
	first := skip(s.b, r.start, r.end)
	if first == r.end {
		s.closeBlock()
		return nil
	}
	if marker(s.b[first]) {
		s.pending = append(s.pending, r)
		return nil
	}
	e := newEntry(r, s.pending)
	s.pending = nil
	if s.b[first] == '[' {
		return s.addSection(first, e)
	}
	return s.addKey(first, e)
}

func (s *stream) addSection(first int, e *entry) error {
	b := s.b
	end := bytes.IndexByte(b[first:e.end], ']')
	if end < 0 {
		return s.at(e.end, "missing ]")
	}
	end += first
	e.keyStart = skip(b, first+1, end)
	e.keyEnd = trim(b, e.keyStart, end)
	name := string(b[e.keyStart:e.keyEnd])
	if !validKey(name, true) {
		return s.at(e.keyStart, "invalid section name")
	}
	if _, ok := s.names[name]; ok {
		return s.at(e.keyStart, "duplicate section name")
	}
	if err := s.tailComment(end+1, &e.layout, "invalid section tail"); err != nil {
		return err
	}
	s.finishSection()
	s.names[name] = struct{}{}
	s.seen = make(map[string]struct{})
	e.item.Kind = intact.Object
	e.item.Start, e.item.End = -1, -1
	s.section = &e.item
	s.root.Keys = append(s.root.Keys, name)
	s.root.Children = append(s.root.Children, s.section)
	return nil
}

func (s *stream) addKey(first int, e *entry) error {
	b := s.b
	delim := first
	for delim < e.end && b[delim] != '=' && b[delim] != ':' {
		delim++
	}
	if delim == e.end {
		return s.at(e.end, "missing delimiter")
	}
	if delim == first {
		return s.at(first, "invalid key")
	}
	e.keyStart = first
	e.keyEnd = trim(b, first, delim)
	name := string(b[first:e.keyEnd])
	if _, ok := s.seen[name]; ok {
		return s.at(first, "duplicate key")
	}
	if err := s.parseValue(delim+1, e); err != nil {
		return err
	}
	s.seen[name] = struct{}{}
	s.section.Keys = append(s.section.Keys, name)
	s.section.Children = append(s.section.Children, &e.item)
	l := layoutOf(s.section)
	l.last = e.next
	l.foot = nil
	return nil
}
