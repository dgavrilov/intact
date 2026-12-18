package toml

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/toml/internal/parser"
)

type source []byte
type span struct{ lo, hi int }

// A dotted key has several logical parents but only one physical owner.
// Track each spelling, including occurrences in later table headers.
type layout struct {
	keys     []span
	row      span  // assignment, array element or explicit header, excluding trivia
	previous int   // end of preceding token, or of the last expression for the root
	comma    int   // following comma, or zero
	index    int32 // position of an explicit header among all headers
	depth    uint16
	kind     definition
	owner    *core.Item
	entries  []*core.Item // assignments in physical order (including dotted ones)
}

func info(n *core.Item) *layout { return n.Meta.(*layout) }

func item(kind intact.Kind) *core.Item {
	return &core.Item{Kind: kind, Meta: &layout{}, Start: -1, End: -1}
}

func raw(n *parser.Node) span {
	return span{int(n.Raw.Offset), int(n.Raw.Offset) + int(n.Raw.Length)}
}
