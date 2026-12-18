package ini

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

func (backend) Apply(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	x := c.Target
	switch c.Op {
	case core.OpComments:
		return changeComments(src, root, x, c.Comments)
	case core.OpRename:
		if !validKey(c.Name, x.Kind == intact.Object) {
			return nil, intact.ErrInvalidPath
		}
		l := layoutOf(x)
		return core.Splice(src, l.keyStart, l.keyEnd, []byte(c.Name)), nil
	case core.OpDelete:
		if x.Kind == intact.String {
			return core.Splice(src, x.From, x.To, nil), nil
		}
		w := newEditor(src)
		w.removeSection(x)
		return w.finish(), nil
	case core.OpSet:
		if x != nil && x.Kind == intact.String {
			text, err := renderValue(src, x, c.Value)
			if err != nil {
				return nil, err
			}
			return core.Splice(src, x.Start, x.End, []byte(text)), nil
		}
		return setMapping(src, root, c)
	}
	return nil, intact.ErrUnsupported
}
