package jsonc

import (
	"bytes"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/jsonc/internal/parser"
)

type stream struct {
	reader  parser.Reader
	src     []byte
	format  string
	items   []core.Item
	entries []entry
}

const chunkSize = 64

// item and newEntry allocate in chunks.
func (s *stream) item() *core.Item {
	if len(s.items) == 0 {
		s.items = make([]core.Item, chunkSize)
	}
	n := &s.items[0]
	s.items = s.items[1:]
	return n
}

func (s *stream) newEntry() *entry {
	if len(s.entries) == 0 {
		s.entries = make([]entry, chunkSize)
	}
	e := &s.entries[0]
	s.entries = s.entries[1:]
	return e
}

func readStream(src []byte, strict bool) (*core.Item, error) {
	s := stream{reader: parser.New(src, strict), src: src, format: "JSONC"}
	if strict {
		s.format = "JSON"
	}
	root, err := s.value(0)
	if err != nil {
		return nil, err
	}
	if err := s.reader.Finish(); err != nil {
		return nil, s.at(s.reader.Position(), err)
	}
	root.Meta = &entry{start: root.Start, next: len(src), index: -1}
	return root, nil
}

func (s *stream) at(offset int, err error) error {
	prefix := s.src[:offset]
	line := 1 + bytes.Count(prefix, []byte{'\n'})
	column := 1 + utf8.RuneCount(prefix[lineStart(prefix, offset):])
	return fmt.Errorf("%s: line %d, column %d: %w", s.format, line, column, err)
}

func (s *stream) value(depth int) (*core.Item, error) {
	if depth > core.MaxDepth {
		return nil, s.at(s.reader.Position(), fmt.Errorf("%w: tree exceeds depth limit", intact.ErrUnsupported))
	}
	t, err := s.reader.Read()
	if err != nil {
		return nil, s.at(s.reader.Position(), err)
	}
	n := s.item()
	n.Start = t.Start
	switch t.Kind {
	case '{':
		n.Kind = intact.Object
		err = s.collection(n, '}', depth)
	case '[':
		n.Kind = intact.Array
		err = s.collection(n, ']', depth)
	default:
		setLiteral(n, t.Literal)
	}
	if err != nil {
		return nil, err
	}
	n.End = s.reader.Position()
	return n, nil
}

func (s *stream) member(n *core.Item) (int, error) {
	key, err := s.reader.Name()
	if err != nil {
		return 0, s.at(s.reader.Position(), err)
	}
	n.Keys = append(n.Keys, key.Literal.DecodeString())
	return key.Start + len(key.Literal), nil
}

// Smaller objects find duplicate keys by a linear search.
const keyIndexMin = 16

// Check the completed object so the temporary index needs only one allocation
// plan and nested objects do not hold live indexes at the same time.
func (s *stream) uniqueKeys(n *core.Item) error {
	if len(n.Keys) < keyIndexMin {
		for i := 1; i < len(n.Keys); i++ {
			if slices.Contains(n.Keys[:i], n.Keys[i]) {
				return s.duplicate(n, i)
			}
		}
		return nil
	}
	seen := make(map[string]struct{}, len(n.Keys))
	for i, name := range n.Keys {
		if _, ok := seen[name]; ok {
			return s.duplicate(n, i)
		}
		seen[name] = struct{}{}
	}
	return nil
}

func (s *stream) duplicate(n *core.Item, i int) error {
	return s.at(n.Children[i].Meta.(*entry).start, fmt.Errorf("duplicate key %.80q", n.Keys[i]))
}

func (s *stream) collection(n *core.Item, closeByte byte, depth int) error {
	var e *entry
	prev := n.Start + 1
	for {
		i := len(n.Children)
		comma, done, err := s.reader.Next(closeByte, i == 0)
		if err != nil {
			return s.at(s.reader.Position(), err)
		}
		// The next token closes the preceding child's comment gap.
		if i > 0 {
			child := n.Children[i-1]
			e.comma, e.next = comma, s.reader.Position()
			child.From, child.To = extent(s.src, child)
			prev = child.End
		}
		if done {
			s.reader.Close()
			return s.uniqueKeys(n)
		}
		e = s.newEntry()
		*e = entry{start: s.reader.Position(), prev: prev, index: i}
		if n.Kind == intact.Object {
			e.keyEnd, err = s.member(n)
			if err != nil {
				return err
			}
		}
		child, err := s.value(depth + 1)
		if err != nil {
			return err
		}
		child.Meta = e
		n.Children = append(n.Children, child)
	}
}
