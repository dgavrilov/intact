package jsonc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/jsonc/internal/parser"
)

func setLiteral(n *core.Item, value parser.Literal) error {
	switch value.Kind() {
	case 'n':
		n.Kind = intact.Null
	case 't', 'f':
		n.Kind, n.Scalar = intact.Bool, value.Bool()
	case '"':
		n.Kind, n.Scalar = intact.String, value.String()
	case '0':
		var err error
		if bytes.ContainsAny(value, ".eE") {
			n.Kind = intact.Float
			n.Scalar, err = strconv.ParseFloat(string(value), 64)
		} else {
			n.Kind = intact.Integer
			n.Scalar, err = strconv.ParseInt(string(value), 10, 64)
		}
		if errors.Is(err, strconv.ErrRange) {
			n.Scalar = json.Number(value)
		} else if err != nil {
			return fmt.Errorf("number at byte %d: %w", n.Start, err)
		}
	}
	return nil
}
