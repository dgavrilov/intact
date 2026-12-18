package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
)

func formatPath(path []any) string {
	if len(path) == 0 {
		return "[]"
	}
	var b strings.Builder
	for _, step := range path {
		b.WriteByte('[')
		switch k := step.(type) {
		case string:
			b.WriteString(strconv.Quote(k))
		case int:
			b.WriteString(strconv.Itoa(k))
		default:
			fmt.Fprintf(&b, "%T", k)
		}
		b.WriteByte(']')
	}
	return b.String()
}

// Build an index only for repeated reads of a wide object. Retain at most
// one index per revision; a successful edit replaces the entire revision.
type lookupCache struct {
	parent *Item
	index  map[string]*Item
	reads  int
}

func (c *lookupCache) find(parent *Item, key string) *Item {
	const wideObject = 64
	if len(parent.Keys) >= wideObject {
		if c.parent != parent {
			*c = lookupCache{parent: parent}
		}
		if c.index != nil {
			return c.index[key]
		}
		c.reads++
		if c.reads == 16 {
			c.index = make(map[string]*Item, len(parent.Keys))
			for i, k := range parent.Keys {
				c.index[k] = parent.Children[i]
			}
			return c.index[key]
		}
	}
	if i := slices.Index(parent.Keys, key); i >= 0 {
		return parent.Children[i]
	}
	return nil
}

func (n Node) resolve() (parent, target *Item, err error) {
	if err = n.d.ready(); err != nil {
		return nil, nil, err
	}
	target = n.d.root
	for i, step := range n.path {
		parent = target
		if target, err = n.d.lookup.child(parent, step); err != nil {
			if i != len(n.path)-1 {
				parent = nil
			}
			return parent, nil, err
		}
	}
	return parent, target, nil
}

// child selects one path step below parent.
func (c *lookupCache) child(parent *Item, step any) (*Item, error) {
	switch k := step.(type) {
	case string:
		return c.member(parent, k)
	case int:
		return element(parent, k)
	default:
		return nil, intact.ErrInvalidPath
	}
}

func (c *lookupCache) member(parent *Item, key string) (*Item, error) {
	if !utf8.ValidString(key) {
		return nil, intact.ErrInvalidPath
	}
	if parent.Kind != intact.Object {
		return nil, intact.ErrTypeMismatch
	}
	x := c.find(parent, key)
	if x == nil {
		return nil, intact.ErrNotFound
	}
	return x, nil
}

func element(parent *Item, index int) (*Item, error) {
	if index < 0 {
		return nil, intact.ErrOutOfRange
	}
	if parent.Kind != intact.Array {
		return nil, intact.ErrTypeMismatch
	}
	if index >= len(parent.Children) {
		return nil, intact.ErrOutOfRange
	}
	return parent.Children[index], nil
}
