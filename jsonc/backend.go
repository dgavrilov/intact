package jsonc

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/jsonc/internal/parser"
)

type backend struct{ strict bool }

// RepeatedKeys keeps a repeated key; reads use its last occurrence.
func (backend) RepeatedKeys() bool { return true }

func (b backend) Parse(src []byte) (*core.Item, error) {
	return readStream(src, b.strict)
}

func (b backend) Apply(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	switch c.Op {
	case core.OpSet, core.OpInsert:
		l := valueLayout(src, root, &c)
		value, err := l.appendValue(nil, c.Value, 0)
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
		member := append(parser.AppendString(nil, key), l.colon...)
		return insert(src, c.Parent, len(c.Parent.Children), append(member, value...))
	case core.OpRename:
		e := c.Target.Meta.(*entry)
		return core.Splice(src, e.start, e.keyEnd, parser.AppendString(nil, c.Name)), nil
	case core.OpDelete:
		return remove(src, c.Parent, c.Target), nil
	case core.OpComments:
		if !b.strict {
			return setComments(src, &c)
		}
	}
	return nil, intact.ErrUnsupported
}
