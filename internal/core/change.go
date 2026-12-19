package core

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
)

// Set replaces the value or adds one key to an existing mapping.
func (n Node) Set(v any) error { return n.change(Change{Op: OpSet, Value: v}) }

// Delete removes a mapping entry or array element. Missing keys are a no-op.
func (n Node) Delete() error { return n.change(Change{Op: OpDelete}) }

// Rename changes a mapping key without replacing a sibling.
func (n Node) Rename(name string) error { return n.change(Change{Op: OpRename, Name: name}) }

// Insert adds an element before index, including at the end of an array.
func (n Node) Insert(index int, v any) error {
	return n.change(Change{Op: OpInsert, Index: index, Value: v})
}

// Append adds one element at the end of an array.
func (n Node) Append(v any) error { return n.change(Change{Op: opAppend, Value: v}) }

// SetComments replaces all comment fields of the selected node.
func (n Node) SetComments(c intact.Comments) error {
	return n.change(Change{Op: OpComments, Comments: c})
}

// SetLineComment replaces the same-line comment. An empty string clears it.
func (n Node) SetLineComment(text string) error {
	return n.change(Change{Op: opLine, Comments: intact.Comments{Line: text}})
}

// SetHeadComment replaces the contiguous preceding comment block.
func (n Node) SetHeadComment(lines ...string) error {
	return n.change(Change{Op: opHead, Comments: intact.Comments{Head: lines}})
}

// SetFootComment replaces the trailing comment block.
func (n Node) SetFootComment(lines ...string) error {
	return n.change(Change{Op: opFoot, Comments: intact.Comments{Foot: lines}})
}

func (n Node) change(c Change) error {
	if err := n.d.ready(); err != nil {
		return err
	}
	if n.d.active != nil {
		return n.d.active.abort(intact.ErrTransaction)
	}
	if tx := n.d.tx; tx != nil && tx.failure != nil {
		return tx.failure
	}
	if err := n.apply(c); err != nil {
		return n.d.tx.abort(fmt.Errorf("%s %s: %w", c.Op, formatPath(n.path), err))
	}
	return nil
}

func (d *Document) nullable() bool {
	policy, ok := d.backend.(interface{ RejectNull() bool })
	return !ok || !policy.RejectNull()
}

func (n Node) apply(c Change) error {
	c.Path = n.path
	var err error
	c.Parent, c.Target, err = n.resolve()
	if errors.Is(err, intact.ErrNotFound) {
		if c.Op == OpDelete {
			return nil
		}
		if c.Op == OpSet && c.Parent != nil {
			err = nil
		}
	}
	if err != nil {
		return err
	}
	noop, err := n.check(&c)
	if err != nil || noop {
		return err
	}
	all, err := n.d.checkRepeats(&c)
	if err != nil {
		return err
	}
	if all {
		return n.deleteAll(c)
	}
	return n.d.commit(c)
}

// check validates c and converts it to an exported operation. It reports true when c changes nothing.
func (n Node) check(c *Change) (bool, error) {
	switch c.Op {
	case OpRename:
		return checkRename(c)
	case OpDelete:
		if c.Parent == nil {
			return false, intact.ErrUnsupported
		}
	case OpInsert, opAppend:
		if err := checkInsert(c); err != nil {
			return false, err
		}
	case OpComments, opHead, opFoot, opLine:
		return n.checkComments(c)
	}
	if c.Op == OpSet || c.Op == OpInsert {
		return n.checkValue(c)
	}
	return false, nil
}

func checkRename(c *Change) (bool, error) {
	if c.Parent == nil || c.Parent.Kind != intact.Object {
		return false, intact.ErrTypeMismatch
	}
	if c.Name == c.Path[len(c.Path)-1] {
		return true, nil
	}
	if slices.Contains(c.Parent.Keys, c.Name) {
		return false, intact.ErrAlreadyExists
	}
	if !utf8.ValidString(c.Name) {
		return false, intact.ErrEncoding
	}
	return false, nil
}

func checkInsert(c *Change) error {
	if c.Target.Kind != intact.Array {
		return intact.ErrTypeMismatch
	}
	if c.Op == opAppend {
		c.Op = OpInsert
		c.Index = len(c.Target.Children)
	}
	if c.Index < 0 || c.Index > len(c.Target.Children) {
		return intact.ErrOutOfRange
	}
	return nil
}

func (n Node) checkComments(c *Change) (bool, error) {
	old, err := n.d.backend.Comments(n.d.text, n.d.root, c.Path, c.Target)
	if err != nil {
		return false, classify("comments", err)
	}
	next := mergeComments(old, c)
	if (c.Op == opLine || c.Op == OpComments) && next.Line == "" && old.Line == "" {
		c.ClearLine = n.d.hasLineComment(c.Target)
	}
	if !c.ClearLine && sameComments(next, old) {
		return true, nil
	}
	if badChange(old, next) {
		return false, intact.ErrUnsupported
	}
	c.Op = OpComments
	c.Comments = next
	return false, nil
}

func (d *Document) hasLineComment(x *Item) bool {
	b, ok := d.backend.(interface{ HasLineComment([]byte, *Item) bool })
	return ok && b.HasLineComment(d.text, x)
}

// mergeComments replaces the comment fields that c selects.
func mergeComments(old intact.Comments, c *Change) intact.Comments {
	switch c.Op {
	case opHead:
		old.Head = c.Comments.Head
	case opLine:
		old.Line = c.Comments.Line
	case opFoot:
		old.Foot = c.Comments.Foot
	default:
		return c.Comments
	}
	return old
}

// badChange validates only the fields that differ from the current comments.
func badChange(old, next intact.Comments) bool {
	return next.Line != old.Line && badComment(next.Line) ||
		!slices.Equal(next.Head, old.Head) && slices.ContainsFunc(next.Head, badComment) ||
		!slices.Equal(next.Foot, old.Foot) && slices.ContainsFunc(next.Foot, badComment)
}

func badComment(s string) bool { return strings.ContainsAny(s, "\r\n\x00") || !utf8.ValidString(s) }

func (n Node) checkValue(c *Change) (bool, error) {
	v, err := normalize(c.Value, 0)
	if err != nil {
		return false, err
	}
	// A format can give its own types the form they take after a reparse.
	if f, ok := n.d.backend.(interface{ Normalize(any) (any, error) }); ok {
		if v, err = f.Normalize(v); err != nil {
			return false, err
		}
	}
	c.Value = v
	if c.Op == OpSet && c.Target != nil && equalValue(c.Target, v) {
		return true, nil
	}
	if v == nil && !n.d.nullable() {
		return false, intact.ErrUnsupported
	}
	return false, nil
}
