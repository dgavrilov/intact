package jsonc

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/jsonc/internal/parser"
)

func setLiteral(n *core.Item, value parser.Literal) error {
	switch value[0] {
	case 'n':
		n.Kind = intact.Null
	case 't', 'f':
		n.Kind, n.Scalar = intact.Bool, value[0] == 't'
	case '"':
		s, err := value.DecodeString()
		if err != nil {
			return err
		}
		n.Kind, n.Scalar = intact.String, s
	default:
		n.Kind, n.Scalar = core.ParseNumber(value)
	}
	return nil
}
