package core

import (
	"maps"
	"slices"

	"github.com/dgavrilov/intact"
)

// ReconcileMapping applies a root replacement to a private UTF-8 revision. Only
// changed leaves reach the backend. A rejected edit discards the entire plan.
func ReconcileMapping(b Backend, src []byte, root *Item, fields map[string]any) ([]byte, error) {
	d := Document{backend: b, charset: charset{id: intact.UTF8}, revision: revision{root: root, text: src, body: src}}
	if err := d.At().reconcile(root, fields); err != nil {
		return nil, err
	}
	return d.text, nil
}

func (n Node) reconcile(old *Item, next any) error {
	if fields, ok := next.(map[string]any); ok && old.Kind == intact.Object {
		return n.reconcileObject(old, fields)
	}
	if elems, ok := next.([]any); ok && old.Kind == intact.Array {
		return n.reconcileArray(old, elems)
	}
	if equalValue(old, next) {
		return nil
	}
	return n.Set(next)
}

func (n Node) reconcileObject(old *Item, fields map[string]any) error {
	// Add before removing so that a dotted table does not lose its last definition.
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if slices.Contains(old.Keys, key) {
			continue
		}
		if err := n.At(key).Set(fields[key]); err != nil {
			return err
		}
	}
	for i, key := range old.Keys {
		var err error
		if v, keep := fields[key]; keep {
			err = n.At(key).reconcile(old.Children[i], v)
		} else {
			err = n.At(key).Delete()
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (n Node) reconcileArray(old *Item, elems []any) error {
	for i, v := range elems {
		var err error
		if i < len(old.Children) {
			err = n.At(i).reconcile(old.Children[i], v)
		} else {
			err = n.Append(v)
		}
		if err != nil {
			return err
		}
	}
	for i := len(old.Children) - 1; i >= len(elems); i-- {
		if err := n.At(i).Delete(); err != nil {
			return err
		}
	}
	return nil
}
