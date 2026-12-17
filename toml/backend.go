package toml

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

type backend struct{}

func (backend) Parse(src []byte) (*core.Item, error) { return readStream(src) }

func (backend) Apply(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	s := source(src)
	switch c.Op {
	case core.OpRename:
		return s.rename(c.Target, c.Name)
	case core.OpComments:
		return s.changeComments(root, c.Target, c.Comments)
	case core.OpInsert:
		return s.insert(c.Target, c.Index, c.Value)
	case core.OpDelete:
		return s.delete(root, c)
	case core.OpSet:
		return s.set(root, c)
	default:
		return nil, intact.ErrUnsupported
	}
}
