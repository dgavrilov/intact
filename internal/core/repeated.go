package core

import (
	"errors"
	"fmt"
	"slices"

	"github.com/dgavrilov/intact"
)

// A backend with this method keeps repeated object keys. Reads use the last
// occurrence of a key; Delete removes every occurrence; other edits of a
// repeated key, or below it, return ErrUnsupported.
type repeatedKeys interface{ RepeatedKeys() bool }

func allowsRepeats(b Backend) bool {
	policy, ok := b.(repeatedKeys)
	return ok && policy.RepeatedKeys()
}

// keyIndex returns the index of the last occurrence of key.
func keyIndex(keys []string, key string) int {
	for i, k := range slices.Backward(keys) {
		if k == key {
			return i
		}
	}
	return -1
}

// markRepeated flags the objects that repeat a key.
func markRepeated(x *Item) {
	for _, child := range x.Children {
		markRepeated(child)
	}
	if x.Kind != intact.Object || len(x.Keys) < 2 {
		return
	}
	const indexMin = 16
	if len(x.Keys) < indexMin {
		for i := 1; i < len(x.Keys); i++ {
			if slices.Contains(x.Keys[:i], x.Keys[i]) {
				x.repeated = true
				return
			}
		}
		return
	}
	seen := make(map[string]struct{}, len(x.Keys))
	for _, key := range x.Keys {
		if _, ok := seen[key]; ok {
			x.repeated = true
			return
		}
		seen[key] = struct{}{}
	}
}

// shadowed reports whether the key at i occurs again later.
func shadowed(x *Item, i int) bool {
	return x.repeated && keyIndex(x.Keys, x.Keys[i]) != i
}

func hasRepeats(x *Item) bool {
	return x.repeated || slices.ContainsFunc(x.Children, hasRepeats)
}

// checkRepeats rejects changes of or below a repeated key. It reports true
// when c deletes a repeated key.
func (d *Document) checkRepeats(c *Change) (bool, error) {
	x := d.root
	for i, step := range c.Path {
		key, ok := step.(string)
		if ok && x.repeated && slices.Index(x.Keys, key) != keyIndex(x.Keys, key) {
			if i == len(c.Path)-1 && c.Op == OpDelete {
				return true, nil
			}
			return false, fmt.Errorf("%w: repeated key %q", intact.ErrUnsupported, key)
		}
		next, err := d.lookup.child(x, step)
		if err != nil {
			break
		}
		x = next
	}
	if c.Op == OpSet && c.Target != nil && hasRepeats(c.Target) {
		return false, fmt.Errorf("%w: value has repeated keys", intact.ErrUnsupported)
	}
	return false, nil
}

// deleteAll removes every occurrence of the last path step, starting with the
// last one. A failure restores the revision before the first deletion.
func (n Node) deleteAll(c Change) error {
	saved := n.d.revision
	for {
		if err := n.d.commit(c); err != nil {
			n.d.revision = saved
			return err
		}
		var err error
		c.Parent, c.Target, err = n.resolve()
		if errors.Is(err, intact.ErrNotFound) {
			return nil
		}
		if err != nil {
			n.d.revision = saved
			return err
		}
	}
}
