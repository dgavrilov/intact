package jsonc

import (
	"fmt"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/jsonc/internal/parser"
)

type backend struct{ strict bool }

func (b backend) Parse(src []byte) (*core.Item, error) {
	v, err := parser.Parse(src, b.strict)
	if err != nil {
		return nil, fmt.Errorf("JSONC: %w", err)
	}
	return item(src, v, entry{start: v.StartOffset, next: len(src), index: -1})
}

func (b backend) Apply(src []byte, _ *core.Item, c core.Change) ([]byte, error) {
	switch c.Op {
	case core.OpSet, core.OpInsert:
		value, err := appendValue(nil, c.Value)
		if err != nil {
			return nil, err
		}
		if c.Op == core.OpInsert {
			return insert(src, c.Target, c.Index, value)
		}
		if c.Target != nil {
			return core.Splice(src, c.Target.Start, c.Target.End, value), nil
		}
		key := c.Path[len(c.Path)-1].(string)
		member := append(parser.String(key), colon(src, c.Parent)...)
		return insert(src, c.Parent, len(c.Parent.Children), append(member, value...))
	case core.OpRename:
		e := c.Target.Meta.(entry)
		return core.Splice(src, e.start, e.keyEnd, parser.String(c.Name)), nil
	case core.OpDelete:
		return remove(src, c.Parent, c.Target), nil
	case core.OpComments:
		if !b.strict {
			return setComments(src, c.Target, c.Comments)
		}
	}
	return nil, intact.ErrUnsupported
}
