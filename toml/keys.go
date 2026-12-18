package toml

import (
	"fmt"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/toml/internal/parser"
)

type qualifiedKey struct {
	parent *core.Item
	name   string
}

type definition uint8

const (
	implicitTable definition = iota // a in [a.b]
	dottedTable                     // a in a.b = 1
	explicitTable
	arrayTable
	assignedValue
)

func definitionOf(kind parser.Kind, last bool) definition {
	if kind == parser.KeyValue {
		if last {
			return assignedValue
		}
		return dottedTable
	}
	if !last {
		return implicitTable
	}
	if kind == parser.ArrayTable {
		return arrayTable
	}
	return explicitTable
}

// A header can traverse any table but can only declare an implicit table.
// A dotted assignment can extend only another dotted assignment.
func (old definition) permits(next definition) bool {
	switch next {
	case implicitTable:
		return old != assignedValue
	case explicitTable:
		return old == implicitTable
	case dottedTable, arrayTable:
		return old == next
	default:
		return false
	}
}

func (s stream) bind(parent *core.Item, expr *parser.Node) (*core.Item, int, error) {
	var end int
	for it := expr.Key(); it.Next(); {
		part := it.Node()
		r := raw(part)
		depth := info(parent).depth + 1
		if depth > core.MaxDepth {
			return nil, 0, s.errorAt(r.lo, intact.ErrUnsupported, "tree exceeds depth limit")
		}
		key := qualifiedKey{parent, string(part.Data)}
		next := definitionOf(expr.Kind, it.IsLast())
		node := s.keys[key]
		switch {
		case node == nil:
			node = item(intact.Object)
			info(node).kind, info(node).depth = next, depth
			parent.Keys = append(parent.Keys, key.name)
			parent.Children = append(parent.Children, node)
			s.keys[key] = node
		case !info(node).kind.permits(next):
			return nil, 0, s.errorAt(r.lo, intact.ErrSyntax, fmt.Sprintf("key %q already defined", key.name))
		case next == explicitTable:
			info(node).kind = next
		}
		parent = node
		info(parent).keys = append(info(parent).keys, r)
		end = r.hi
		if next == arrayTable {
			parent.Kind = intact.Array
			if depth == core.MaxDepth {
				return nil, 0, s.errorAt(r.lo, intact.ErrUnsupported, "tree exceeds depth limit")
			}
			child := item(intact.Object)
			info(child).depth = depth + 1
			parent.Children = append(parent.Children, child)
		}
		if info(parent).kind == arrayTable {
			parent = parent.Children[len(parent.Children)-1]
		}
	}
	return parent, end, nil
}
