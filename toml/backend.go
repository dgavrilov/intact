package toml

import (
	"bytes"
	"fmt"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/pelletier/go-toml/v2"
	ast "github.com/pelletier/go-toml/v2/unstable"
)

type backend struct{}
type source []byte
type span struct{ lo, hi int }

// A dotted key has several logical parents but only one physical owner.
// Track each spelling, including occurrences in later table headers.
type layout struct {
	keys     []span
	row      span // assignment, array element or explicit header, excluding trivia
	previous int  // end of preceding token, or of the last expression for the root
	comma    int  // following comma, or zero
	index    int  // position of an explicit header among all headers
	owner    *core.Item
	entries  []*core.Item // assignments in physical order (including dotted ones)
}

func info(n *core.Item) *layout { return n.Meta.(*layout) }

func item(kind intact.Kind) *core.Item {
	return &core.Item{Kind: kind, Meta: &layout{}, Start: -1, End: -1}
}

func raw(n *ast.Node) span {
	return span{int(n.Raw.Offset), int(n.Raw.Offset) + int(n.Raw.Length)}
}

func (s source) line(i int) int { return bytes.LastIndexByte(s[:i], '\n') + 1 }

func (s source) after(i int) int {
	if j := bytes.IndexByte(s[i:], '\n'); j >= 0 {
		return i + j + 1
	}
	return len(s)
}

func (s source) spaces(i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func (s source) trivia(i int) int {
	for i < len(s) {
		switch s[i] {
		case '#':
			i = s.after(i)
		case ' ', '\t', '\r', '\n':
			i++
		default:
			return i
		}
	}
	return i
}

// The decoder validates table redefinitions and provides native scalar values.
// The streaming syntax tree supplies order and spans, never retained across expressions.
func (backend) Parse(src []byte) (*core.Item, error) {
	var values map[string]any
	if err := toml.Unmarshal(src, &values); err != nil {
		return nil, fmt.Errorf("TOML: %w", err)
	}
	s := source(src)
	root := item(intact.Object)
	root.Start, root.End = 0, len(src)
	current, data := root, values
	var p ast.Parser
	p.Reset(src)
	var previous int
	var headers []*core.Item
	for p.NextExpression() {
		expr := p.Expression()
		if expr.Kind == ast.KeyValue {
			n, err := s.assignment(current, data, expr)
			if err != nil {
				return nil, err
			}
			info(n).previous, previous = previous, n.End
			continue
		}
		table, value, end := bind(root, values, expr)
		current, data = table, value.(map[string]any)
		info(current).index = len(headers)
		headers = append(headers, current)
		width := 1
		if expr.Kind == ast.ArrayTable {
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

// Cache bindings in the temporary decoded maps so repeated prefixes resolve in
// constant time. Each [[header]] starts a fresh scope for all its descendants.
type binding struct {
	node  *core.Item
	value any
}

func bind(parent *core.Item, data map[string]any, expr *ast.Node) (*core.Item, any, int) {
	var end int
	var value any
	for it := expr.Key(); it.Next(); {
		key := string(it.Node().Data)
		value = data[key]
		var child *core.Item
		if b, ok := value.(binding); ok {
			child, value = b.node, b.value
		} else {
			child = item(intact.Object)
			parent.Keys = append(parent.Keys, key)
			parent.Children = append(parent.Children, child)
			if !it.IsLast() || expr.Kind != ast.KeyValue {
				data[key] = binding{child, value}
			}
		}
		r := raw(it.Node())
		info(child).keys = append(info(child).keys, r)
		end = r.hi
		if it.IsLast() && expr.Kind == ast.ArrayTable {
			child.Kind = intact.Array
			child.Children = append(child.Children, item(intact.Object))
		}
		if child.Kind == intact.Array {
			i := len(child.Children) - 1
			child, value = child.Children[i], value.([]any)[i]
		}
		parent = child
		if !it.IsLast() {
			data = value.(map[string]any)
		}
	}
	return parent, value, end
}

func (s source) assignment(owner *core.Item, data map[string]any, expr *ast.Node) (*core.Item, error) {
	n, v, end := bind(owner, data, expr)
	info(n).row, info(n).owner = raw(expr), owner
	info(owner).entries = append(info(owner).entries, n)
	n.Start = s.spaces(s.spaces(end) + 1)
	return n, s.value(n, v, expr.Value())
}

var kinds = [...]intact.Kind{
	ast.String: intact.String, ast.Integer: intact.Integer, ast.Float: intact.Float, ast.Bool: intact.Bool,
	ast.LocalDate: intact.Date, ast.LocalTime: intact.Time, ast.LocalDateTime: intact.DateTime, ast.DateTime: intact.DateTime,
	ast.Array: intact.Array, ast.InlineTable: intact.Object,
}

// Containers lack a complete Raw range. Walk only punctuation and trivia
// between parser-delimited tokens, including strings spanning multiple lines.
func (s source) value(n *core.Item, v any, expr *ast.Node) error {
	n.Kind = kinds[expr.Kind]
	if n.Kind != intact.Object && n.Kind != intact.Array {
		n.End, n.Scalar = raw(expr).hi, v
		return nil
	}
	previous := n.Start + 1
	pos := s.trivia(previous)
	for it := expr.Children(); it.Next(); {
		var child *core.Item
		if n.Kind == intact.Object {
			var err error
			child, err = s.assignment(n, v.(map[string]any), it.Node())
			if err != nil {
				return err
			}
		} else {
			child = item(intact.Missing)
			child.Start = pos
			if err := s.value(child, v.([]any)[len(n.Children)], it.Node()); err != nil {
				return err
			}
			info(child).row, info(child).owner = span{pos, child.End}, n
			n.Children = append(n.Children, child)
		}
		info(child).previous = previous
		previous = child.End
		pos = s.trivia(previous)
		if pos < len(s) && s[pos] == ',' {
			info(child).comma = pos
			previous = pos + 1
			pos = s.trivia(previous)
		}
	}
	if pos >= len(s) || s[pos] != ']' && s[pos] != '}' {
		return fmt.Errorf("unresolved container boundary at byte %d", pos)
	}
	n.End = pos + 1
	return nil
}
