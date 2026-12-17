package toml

import (
	"fmt"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/toml/internal/parser"
)

type stream struct {
	source
	keys map[qualifiedKey]binding
}

func readStream(src []byte) (*core.Item, error) {
	s := stream{source: src, keys: make(map[qualifiedKey]binding)}
	root := item(intact.Object)
	root.Start, root.End = 0, len(src)
	current := root
	var p parser.Parser
	p.Reset(src)
	var previous int
	var headers []*core.Item
	for p.NextExpression() {
		expr := p.Expression()
		if expr.Kind == parser.KeyValue {
			n, err := s.assignment(current, expr)
			if err != nil {
				return nil, err
			}
			info(n).previous, previous = previous, n.End
			continue
		}
		table, end, err := s.bind(root, expr)
		if err != nil {
			return nil, err
		}
		current = table
		info(current).index = len(headers)
		headers = append(headers, current)
		width := 1
		if expr.Kind == parser.ArrayTable {
			width = 2
		}
		start := s.spaces(s.line(raw(expr.Child()).lo))
		info(current).row = span{start, s.spaces(end) + width}
		info(current).previous, previous = previous, info(current).row.hi
	}
	if err := p.Error(); err != nil {
		return nil, fmt.Errorf("TOML: %w", err)
	}
	info(root).previous = previous
	s.tables(root, root, nil, headers)
	return root, nil
}

func (s stream) assignment(owner *core.Item, expr *parser.Node) (*core.Item, error) {
	n, end, err := s.bind(owner, expr)
	if err != nil {
		return nil, err
	}
	info(n).row, info(n).owner = raw(expr), owner
	info(owner).entries = append(info(owner).entries, n)
	n.Start = s.spaces(s.spaces(end) + 1)
	return n, s.value(n, expr.Value())
}

var kinds = [...]intact.Kind{
	parser.String: intact.String, parser.Integer: intact.Integer, parser.Float: intact.Float, parser.Bool: intact.Bool,
	parser.LocalDate: intact.Date, parser.LocalTime: intact.Time, parser.LocalDateTime: intact.DateTime, parser.DateTime: intact.DateTime,
	parser.Array: intact.Array, parser.InlineTable: intact.Object,
}

// Containers lack a complete Raw range. Walk only punctuation and trivia
// between parser-delimited tokens, including strings spanning multiple lines.
func (s stream) value(n *core.Item, expr *parser.Node) error {
	n.Kind = kinds[expr.Kind]
	if n.Kind != intact.Object && n.Kind != intact.Array {
		v, err := scalar(expr)
		if err != nil {
			return fmt.Errorf("TOML at byte %d: %w", n.Start, err)
		}
		n.End, n.Scalar = raw(expr).hi, v
		return nil
	}
	previous := n.Start + 1
	pos := s.trivia(previous)
	for it := expr.Children(); it.Next(); {
		var child *core.Item
		if n.Kind == intact.Object {
			var err error
			child, err = s.assignment(n, it.Node())
			if err != nil {
				return err
			}
		} else {
			child = item(intact.Missing)
			child.Start = pos
			if err := s.value(child, it.Node()); err != nil {
				return err
			}
			info(child).row, info(child).owner = span{pos, child.End}, n
			n.Children = append(n.Children, child)
		}
		info(child).previous = previous
		previous = child.End
		pos = s.trivia(previous)
		if pos < len(s.source) && s.source[pos] == ',' {
			info(child).comma = pos
			previous = pos + 1
			pos = s.trivia(previous)
		}
	}
	if pos >= len(s.source) || s.source[pos] != ']' && s.source[pos] != '}' {
		return fmt.Errorf("unresolved container boundary at byte %d", pos)
	}
	n.End = pos + 1
	return nil
}
