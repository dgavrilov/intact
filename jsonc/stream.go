package jsonc

import (
	"fmt"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/jsonc/internal/parser"
)

func item(src []byte, v parser.Value, e entry) (*core.Item, error) {
	n := &core.Item{Start: v.StartOffset, End: v.EndOffset, Meta: e}
	var err error
	switch value := v.Value.(type) {
	case parser.Literal:
		err = setLiteral(n, value)
	case *parser.Object:
		err = setMembers(src, n, value)
	case *parser.Array:
		err = setElements(src, n, value)
	}
	if err != nil {
		return nil, err
	}
	return n, nil
}

func setMembers(src []byte, n *core.Item, obj *parser.Object) error {
	count := len(obj.Members)
	n.Kind = intact.Object
	n.Keys = make([]string, count)
	n.Children = make([]*core.Item, count)
	seen := make(map[string]bool, count)
	prev := n.Start + 1
	for i := range obj.Members {
		m := &obj.Members[i]
		key := m.Name.Value.(parser.Literal).String()
		if seen[key] {
			return fmt.Errorf("duplicate key %q at byte %d", key, m.Name.StartOffset)
		}
		seen[key] = true
		n.Keys[i] = key
		e := entry{start: m.Name.StartOffset, keyEnd: m.Name.EndOffset, prev: prev, next: n.End - 1, index: i}
		if i+1 < count {
			e.next = obj.Members[i+1].Name.StartOffset
		}
		if err := setChild(src, n, m.Value, e); err != nil {
			return err
		}
		prev = m.Value.EndOffset
	}
	return nil
}

func setElements(src []byte, n *core.Item, arr *parser.Array) error {
	count := len(arr.Elements)
	n.Kind = intact.Array
	n.Children = make([]*core.Item, count)
	prev := n.Start + 1
	for i, val := range arr.Elements {
		e := entry{start: val.StartOffset, prev: prev, next: n.End - 1, index: i}
		if i+1 < count {
			e.next = arr.Elements[i+1].StartOffset
		}
		if err := setChild(src, n, val, e); err != nil {
			return err
		}
		prev = val.EndOffset
	}
	return nil
}

// setChild records the separator after val and stores its item at e.index.
func setChild(src []byte, n *core.Item, val parser.Value, e entry) error {
	e.comma = val.Comma
	c, err := item(src, val, e)
	if err != nil {
		return err
	}
	c.From, c.To = extent(src, c)
	n.Children[e.index] = c
	return nil
}
