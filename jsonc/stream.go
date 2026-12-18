package jsonc

import (
	"bytes"
	"fmt"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/jsonc/internal/parser"
)

const (
	maxStreamBytes = 64 << 20
	maxTreeDepth   = 256
)

type stream struct {
	reader parser.Reader
	src    []byte
	format string
}

func readStream(src []byte, strict bool) (*core.Item, error) {
	s := stream{reader: parser.New(src, strict), src: src, format: "JSONC"}
	if strict {
		s.format = "JSON"
	}
	if len(src) > maxStreamBytes {
		return nil, fmt.Errorf("%w: %s stream too large", intact.ErrUnsupported, s.format)
	}
	root, err := s.value(0)
	if err != nil {
		return nil, err
	}
	if err := s.reader.Finish(); err != nil {
		return nil, s.at(s.reader.Position(), err)
	}
	root.Meta = entry{start: root.Start, next: len(src), index: -1}
	return root, nil
}

func (s *stream) at(offset int, err error) error {
	prefix := s.src[:offset]
	line := 1 + bytes.Count(prefix, []byte{'\n'})
	column := 1 + utf8.RuneCount(prefix[lineStart(prefix, offset):])
	return fmt.Errorf("%s: line %d, column %d: %w", s.format, line, column, err)
}

func (s *stream) value(depth int) (*core.Item, error) {
	if depth > maxTreeDepth {
		return nil, s.at(s.reader.Position(), fmt.Errorf("%w: tree exceeds depth limit", intact.ErrUnsupported))
	}
	t, err := s.reader.Read()
	if err != nil {
		return nil, s.at(s.reader.Position(), err)
	}
	n := &core.Item{Start: t.Start}
	switch t.Kind {
	case '{':
		n.Kind = intact.Object
		err = s.collection(n, '}', depth)
	case '[':
		n.Kind = intact.Array
		err = s.collection(n, ']', depth)
	default:
		if err = setLiteral(n, t.Literal); err != nil {
			return nil, s.at(t.Start, err)
		}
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
	name, err := key.Literal.DecodeString()
	if err != nil {
		return 0, s.at(key.Start, err)
	}
	n.Keys = append(n.Keys, name)
	return key.Start + len(key.Literal), nil
}

// Check the completed object so the temporary index needs only one allocation
// plan and nested objects do not hold live indexes at the same time.
func (s *stream) uniqueKeys(n *core.Item) error {
	if len(n.Keys) < 2 {
		return nil
	}
	seen := make(map[string]struct{}, len(n.Keys))
	for i, name := range n.Keys {
		if _, ok := seen[name]; ok {
			pos := n.Children[i].Meta.(entry).start
			return s.at(pos, fmt.Errorf("duplicate key %.80q", name))
		}
		seen[name] = struct{}{}
	}
	return nil
}

func (s *stream) collection(n *core.Item, closeByte byte, depth int) error {
	var e entry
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
			child.Meta = e
			child.From, child.To = extent(s.src, child)
			prev = child.End
		}
		if done {
			s.reader.Close()
			return s.uniqueKeys(n)
		}
		e = entry{start: s.reader.Position(), prev: prev, index: i}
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
		n.Children = append(n.Children, child)
	}
}
