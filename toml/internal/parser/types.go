// Adapted from github.com/pelletier/go-toml/v2 v2.4.3.
// Modified for intact: expression parser subset without decoder bridge or comment nodes.
// From unstable/ast.go and unstable/kind.go
// Copyright (c) 2021 - 2023 Thomas Pelletier
// SPDX-License-Identifier: MIT

package parser

import (
	"errors"
	"fmt"
)

// Iterator over a sequence of nodes.
//
// Starts uninitialized, you need to call Next() first.
//
// For example:
//
//	it := n.Children()
//	for it.Next() {
//		n := it.Node()
//		// do something with n
//	}
type Iterator struct {
	started bool
	node    *Node
}

// Next moves the iterator forward and returns true if points to a node, false
// otherwise.
func (c *Iterator) Next() bool {
	if !c.started {
		c.started = true
	} else if c.node.Valid() {
		c.node = c.node.Next()
	}
	return c.node.Valid()
}

// IsLast returns true if the current node of the iterator is the last
// one. Subsequent calls to Next() will return false.
func (c *Iterator) IsLast() bool {
	return c.node.next == 0
}

// Node returns a pointer to the node pointed at by the iterator.
func (c *Iterator) Node() *Node {
	return c.node
}

// Node in a TOML expression AST.
//
// Depending on Kind, its sequence of children should be interpreted
// differently.
//
//   - Array have one child per element in the array.
//   - InlineTable have one child per key-value in the table (each of kind
//     KeyValue).
//   - KeyValue have at least two children. The first one is the value. The
//     rest make a potentially dotted key.
//   - Table and ArrayTable's children represent a dotted key (same as
//     KeyValue, but without the first node being the value).
//
// When relevant, Raw describes the range of bytes this node is referring to in
// the input document.
type Node struct {
	Kind Kind
	Raw  Range  // Raw bytes from the input.
	Data []byte // Node value (either allocated or referencing the input).

	// References to other nodes, as 1-based indexes into the parser's arena.
	// 0 means no node.
	parser *Parser
	next   int32
	child  int32
}

// Next returns a pointer to the next node, or nil if there is no next node.
func (n *Node) Next() *Node {
	if n.next == 0 {
		return nil
	}
	return &n.parser.nodes[n.next-1]
}

// Child returns a pointer to the first child node of this node. Other children
// can be accessed calling Next on the first child. Returns nil if there is no
// child node.
func (n *Node) Child() *Node {
	if n.child == 0 {
		return nil
	}
	return &n.parser.nodes[n.child-1]
}

// Valid returns true if the node's kind is set (not to Invalid).
func (n *Node) Valid() bool {
	return n != nil && n.Kind != Invalid
}

// Key returns the children nodes making the Key on a supported node. Panics
// otherwise. All returned nodes have kind Key. A simple key
// would return just one element.
func (n *Node) Key() Iterator {
	switch n.Kind {
	case KeyValue:
		value := n.Child()
		if !value.Valid() {
			panic(errors.New("KeyValue should have at least two children"))
		}
		return Iterator{node: value.Next()}
	case Table, ArrayTable:
		return Iterator{node: n.Child()}
	default:
		panic(fmt.Errorf("Key() is not supported on a %s", n.Kind))
	}
}

// Value returns a pointer to the value node of a KeyValue.
// The caller must supply a KeyValue node.
func (n *Node) Value() *Node {
	return n.Child()
}

// Children returns an iterator over a node's children.
func (n *Node) Children() Iterator {
	return Iterator{node: n.Child()}
}

// Range of bytes in the document.
type Range struct {
	Offset uint32
	Length uint32
}

// Kind represents the type of TOML structure contained in a given Node.
type Kind int

const (
	// Invalid represents an invalid meta node.
	Invalid Kind = iota
	// Key represents a key meta node.
	Key

	// Table represents a top-level table.
	Table
	// ArrayTable represents a top-level array table.
	ArrayTable
	// KeyValue represents a top-level key value.
	KeyValue

	// Array represents an array container value.
	Array
	// InlineTable represents an inline table container value.
	InlineTable

	// String represents a string value.
	String
	// Bool represents a boolean value.
	Bool
	// Float represents a floating point value.
	Float
	// Integer represents an integer value.
	Integer
	// LocalDate represents a local date value.
	LocalDate
	// LocalTime represents a local time value.
	LocalTime
	// LocalDateTime represents a local date/time value.
	LocalDateTime
	// DateTime represents a date/time value.
	DateTime
)

// String implementation of fmt.Stringer.
func (k Kind) String() string {
	switch k {
	case Invalid:
		return "Invalid"
	case Key:
		return "Key"
	case Table:
		return "Table"
	case ArrayTable:
		return "ArrayTable"
	case KeyValue:
		return "KeyValue"
	case Array:
		return "Array"
	case InlineTable:
		return "InlineTable"
	case String:
		return "String"
	case Bool:
		return "Bool"
	case Float:
		return "Float"
	case Integer:
		return "Integer"
	case LocalDate:
		return "LocalDate"
	case LocalTime:
		return "LocalTime"
	case LocalDateTime:
		return "LocalDateTime"
	case DateTime:
		return "DateTime"
	}
	panic(fmt.Errorf("Kind.String() not implemented for kind %d", int(k)))
}
