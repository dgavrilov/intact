package core

import (
	"bytes"
	"cmp"
	"slices"

	"github.com/dgavrilov/intact"
)

// ReconcileMapping applies a root replacement to a private UTF-8 revision. Only
// changed leaves reach the backend. A rejected edit discards the entire plan.
func ReconcileMapping(b Backend, src []byte, root *Item, fields map[string]any) ([]byte, error) {
	d := Document{backend: b, charset: charset{id: intact.UTF8}, revision: revision{root: root, text: src, body: src}}
	if out, ok := d.replaceScalars(fields); ok {
		return out, nil
	}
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
	existing := make(map[string]struct{}, len(old.Keys))
	for _, key := range old.Keys {
		existing[key] = struct{}{}
	}
	added := make([]string, 0, len(fields))
	for key := range fields {
		if _, ok := existing[key]; !ok {
			added = append(added, key)
		}
	}
	slices.Sort(added)
	// Add before removing so that a dotted table does not lose its last definition.
	for _, key := range added {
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

// leafEdit replaces the token of one scalar with the backend's own rendering.
type leafEdit struct {
	path []any
	item *Item
	text []byte
}

// replaceScalars handles a replacement that changes only scalar tokens in one
// write. It reports false when the plan needs the general path, which then
// starts again from the unchanged source.
func (d *Document) replaceScalars(fields map[string]any) ([]byte, bool) {
	var edits []leafEdit
	if !collectScalars(d.root, fields, nil, &edits) || len(edits) < 2 {
		return nil, false
	}
	for i := range edits {
		e := &edits[i]
		c := Change{Op: OpSet, Path: e.path, Target: e.item, Value: e.leafValue(fields)}
		out, err := d.backend.Apply(d.text, d.root, c)
		x := e.item
		tail := len(d.text) - x.End
		if err != nil || len(out) < x.Start+tail || !bytes.Equal(out[:x.Start], d.text[:x.Start]) ||
			!bytes.Equal(out[len(out)-tail:], d.text[x.End:]) {
			return nil, false
		}
		e.text = out[x.Start : len(out)-tail]
	}
	slices.SortFunc(edits, func(a, b leafEdit) int { return cmp.Compare(a.item.Start, b.item.Start) })
	out := make([]byte, 0, len(d.text))
	pos := 0
	for _, e := range edits {
		if e.item.Start < pos {
			return nil, false
		}
		out = append(out, d.text[pos:e.item.Start]...)
		out = append(out, e.text...)
		pos = e.item.End
	}
	out = append(out, d.text[pos:]...)
	return out, d.acceptScalars(out, fields, edits)
}

// The new revision must have the old shape, the requested values and the old
// comments of every replaced leaf. Bytes outside the tokens are copied above.
func (d *Document) acceptScalars(out []byte, fields map[string]any, edits []leafEdit) bool {
	root, err := parseRevision(d.backend, out)
	if err != nil || !sameShapeTree(d.root, root) || !equalValue(root, fields) {
		return false
	}
	next := Document{backend: d.backend, revision: revision{root: root, text: out}}
	for _, e := range edits {
		_, after, err := Node{d: &next, path: e.path}.resolve()
		if err != nil {
			return false
		}
		want, err1 := d.backend.Comments(d.text, d.root, e.path, e.item)
		got, err2 := d.backend.Comments(out, root, e.path, after)
		if err1 != nil || err2 != nil || !sameComments(want, got) {
			return false
		}
	}
	return true
}

func (e leafEdit) leafValue(fields map[string]any) any {
	var v any = fields
	for _, step := range e.path {
		switch k := step.(type) {
		case string:
			v = v.(map[string]any)[k]
		case int:
			v = v.([]any)[k]
		}
	}
	return v
}

// collectScalars reports false for an added, removed or reshaped entry.
func collectScalars(old *Item, next any, path []any, edits *[]leafEdit) bool {
	switch old.Kind {
	case intact.Object:
		return collectFields(old, next, path, edits)
	case intact.Array:
		return collectElements(old, next, path, edits)
	}
	if equalValue(old, next) {
		return true
	}
	switch next.(type) {
	case map[string]any, []any:
		return false
	}
	if old.Start < 0 || old.End <= old.Start {
		return false
	}
	*edits = append(*edits, leafEdit{path: path, item: old})
	return true
}

func collectFields(old *Item, next any, path []any, edits *[]leafEdit) bool {
	fields, ok := next.(map[string]any)
	if !ok || len(fields) != len(old.Keys) {
		return false
	}
	for i, key := range old.Keys {
		v, found := fields[key]
		if !found || !collectScalars(old.Children[i], v, append(slices.Clip(path), key), edits) {
			return false
		}
	}
	return true
}

func collectElements(old *Item, next any, path []any, edits *[]leafEdit) bool {
	elems, ok := next.([]any)
	if !ok || len(elems) != len(old.Children) {
		return false
	}
	for i, v := range elems {
		if !collectScalars(old.Children[i], v, append(slices.Clip(path), i), edits) {
			return false
		}
	}
	return true
}

func sameShapeTree(a, b *Item) bool {
	if a.Kind != b.Kind || len(a.Children) != len(b.Children) || !slices.Equal(a.Keys, b.Keys) {
		return a.Kind != intact.Object && a.Kind != intact.Array && b.Kind != intact.Object && b.Kind != intact.Array
	}
	return slices.EqualFunc(a.Children, b.Children, sameShapeTree)
}
