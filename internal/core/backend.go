package core

import "github.com/dgavrilov/intact"

// Operation is a checked mutation. Only the exported operations reach a backend.
type Operation uint8

// Operations passed to Backend.Apply. Unexported values are resolved before that call.
const (
	OpSet Operation = iota + 1
	OpDelete
	OpRename
	OpInsert
	OpComments
	opAppend
	opHead
	opLine
	opFoot
)

// String returns the operation name used in diagnostics.
func (op Operation) String() string {
	names := [...]string{
		OpSet: "set", OpDelete: "delete", OpRename: "rename", OpInsert: "insert",
		OpComments: "comments", opAppend: "append", opHead: "head", opLine: "line", opFoot: "foot",
	}
	if op == 0 || int(op) >= len(names) {
		return "unknown"
	}
	return names[op]
}

// Item describes one immutable value. Mapping keys and children share indexes.
//
// Start and End hold the value token. From and To hold the whole entry: the
// attached head comment, the key, the value and the same-line or foot comment,
// with the final line break in line-based formats. Separators between entries
// stay outside. To <= From marks an entry that is not one contiguous region.
type Item struct {
	Kind       intact.Kind
	Scalar     any
	Keys       []string
	Children   []*Item
	Start, End int
	From, To   int
	Meta       any
	repeated   bool // an object key occurs more than once
}

// Change contains a checked operation against the current revision.
type Change struct {
	Op             Operation
	Path           []any
	Target, Parent *Item
	Value          any
	Name           string
	Index          int
	Comments       intact.Comments
	ClearLine      bool // remove a physical marker even when its text is empty
}

// Backend consumes immutable UTF-8 bytes and returns a fresh buffer for every edit.
type Backend interface {
	Parse([]byte) (*Item, error)
	Apply([]byte, *Item, Change) ([]byte, error)
	Comments([]byte, *Item, []any, *Item) (intact.Comments, error)
}

// Splice replaces the half-open interval [start,end) without mutating src.
func Splice(src []byte, start, end int, replacement []byte) []byte {
	out := make([]byte, 0, len(src)-(end-start)+len(replacement))
	out = append(out, src[:start]...)
	out = append(out, replacement...)
	return append(out, src[end:]...)
}
