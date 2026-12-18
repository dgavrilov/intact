package toml

import (
	"fmt"
	"slices"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/toml/internal/parser"
)

// Smaller tables find a key by a linear search.
const keyIndexMin = 16

// child returns the child of parent with the name, or nil.
func child(parent *core.Item, name string) *core.Item {
	m := info(parent)
	if m.names == nil {
		if len(parent.Keys) < keyIndexMin {
			if i := slices.Index(parent.Keys, name); i >= 0 {
				return parent.Children[i]
			}
			return nil
		}
		m.names = make(map[string]*core.Item, 2*len(parent.Keys))
		for i, k := range parent.Keys {
			m.names[k] = parent.Children[i]
		}
	}
	return m.names[name]
}

func addChild(parent *core.Item, name string, n *core.Item) {
	parent.Keys = append(parent.Keys, name)
	parent.Children = append(parent.Children, n)
	if m := info(parent); m.names != nil {
		m.names[name] = n
	}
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

func (s *stream) bind(parent *core.Item, expr *parser.Node) (*core.Item, int, error) {
	var end int
	for it := expr.Key(); it.Next(); {
		part := it.Node()
		r := raw(part)
		depth := info(parent).depth + 1
		if depth > core.MaxDepth {
			return nil, 0, s.errorAt(r.lo, intact.ErrUnsupported, "tree exceeds depth limit")
		}
		name := string(part.Data)
		next := definitionOf(expr.Kind, it.IsLast())
		node := child(parent, name)
		switch {
		case node == nil:
			node = s.item(intact.Object)
			info(node).kind, info(node).depth = next, depth
			addChild(parent, name, node)
		case !info(node).kind.permits(next):
			return nil, 0, s.errorAt(r.lo, intact.ErrSyntax, fmt.Sprintf("key %q already defined", name))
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
			child := s.item(intact.Object)
			info(child).depth = depth + 1
			parent.Children = append(parent.Children, child)
		}
		if info(parent).kind == arrayTable {
			parent = parent.Children[len(parent.Children)-1]
		}
	}
	return parent, end, nil
}
