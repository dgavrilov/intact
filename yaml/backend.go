package yaml

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"time"

	"gitlab.com/phpboyscout/go/yamldoc"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

type backend struct{}

// meta is the parse state for one revision. Only committed snapshots survive
// their transaction, so comment ownership uses this one.
type meta struct {
	snapshot yamldoc.Snapshot
	pinned   map[yamldoc.Span]bool // anchored nodes that an alias references
}

// wrap adds the failed yamldoc operation to an error. A nil error stays nil.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("YAML %s: %w", op, err)
}

func (backend) Parse(src []byte) (*core.Item, error) {
	// The core already decoded the stream. Do not let YAML auto-detect a
	// second encoding from embedded NULs and return spans in a different unit.
	if bytes.IndexByte(src, 0) >= 0 {
		return nil, fmt.Errorf("NUL in YAML source")
	}
	file, err := yamldoc.Parse(src, yamldoc.Options{})
	if err != nil {
		return nil, fmt.Errorf("YAML: %w", err)
	}
	snapshot := file.Snapshot()
	doc, err := snapshot.Document(0)
	if errors.Is(err, yamldoc.ErrNotFound) {
		// A comments-only stream has no root token. Create the first document on write.
		return &core.Item{Kind: intact.Object, Start: -1, End: -1}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("YAML document: %w", err)
	}
	n, err := doc.Root()
	if err != nil {
		return nil, fmt.Errorf("YAML root: %w", err)
	}
	p := projection{src: src, remaining: yamldoc.DefaultLimits().Projection.Nodes}
	root, err := p.read(n)
	if err != nil {
		return nil, err
	}
	root.Meta = &meta{snapshot: snapshot, pinned: p.pinned}
	return root, nil
}

// Alias occurrences share immutable children, but each still counts towards the
// size of Value's expanded tree. Only completed anchors may be referenced.
type projection struct {
	src       []byte
	anchors   map[yamldoc.Span]anchor
	pinned    map[yamldoc.Span]bool
	remaining int
}

type anchor struct {
	item *core.Item
	size int
}

func (p *projection) read(n yamldoc.Node) (*core.Item, error) {
	s, err := n.Syntax()
	if err != nil {
		return nil, fmt.Errorf("YAML node: %w", err)
	}
	if s.Kind == yamldoc.KindAlias {
		return p.alias(n, s)
	}
	before := p.remaining
	if before == 0 {
		return nil, fmt.Errorf("%w: expanded YAML tree is too large", intact.ErrUnsupported)
	}
	p.remaining--
	v, err := n.Value()
	if err == nil {
		v, err = localTime(n, v)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: YAML value at line %d: %w", intact.ErrUnsupported, s.Location.Start.Line, err)
	}
	span := s.Location.Span
	item := &core.Item{Start: span.Start, End: span.End}
	if err := p.value(item, v, n, s); err != nil {
		return nil, err
	}
	if s.Anchor != "" {
		p.addAnchor(span, item, before-p.remaining)
	}
	return item, nil
}

// alias copies the completed anchor item and charges its size again.
func (p *projection) alias(n yamldoc.Node, s yamldoc.SyntaxInfo) (*core.Item, error) {
	a, err := p.target(n, s)
	if err != nil {
		return nil, err
	}
	alias := *a.item
	alias.Meta = nil
	alias.From, alias.To = 0, 0
	alias.Start, alias.End = s.Location.Span.Start, s.Location.Span.End
	return &alias, nil
}

// target finds the completed anchor of an alias, charges its size and pins it.
func (p *projection) target(n yamldoc.Node, s yamldoc.SyntaxInfo) (anchor, error) {
	hop, err := n.AliasTarget()
	if err != nil {
		return anchor{}, fmt.Errorf("line %d, alias %q: %w", s.Location.Start.Line, s.Alias, err)
	}
	ref, err := hop.Target.Syntax()
	if err != nil {
		return anchor{}, fmt.Errorf("alias %q: %w", s.Alias, err)
	}
	a, ok := p.anchors[ref.Location.Span]
	if !ok || a.size > p.remaining {
		return anchor{}, fmt.Errorf("%w: recursive or oversized alias %q", intact.ErrUnsupported, s.Alias)
	}
	p.remaining -= a.size
	if p.pinned == nil {
		p.pinned = make(map[yamldoc.Span]bool)
	}
	p.pinned[ref.Location.Span] = true
	return a, nil
}

// value sets the kind and content of item from the decoded YAML value of n.
func (p *projection) value(item *core.Item, v any, n yamldoc.Node, s yamldoc.SyntaxInfo) error {
	switch value := v.(type) {
	case yamldoc.Mapping:
		item.Kind = intact.Object
		return p.mapping(item, value)
	case yamldoc.Sequence:
		item.Kind = intact.Array
		return p.sequence(item, value, n, s.Style == yamldoc.StyleBlock)
	case string:
		item.Kind, item.Scalar = intact.String, value
	case bool:
		item.Kind, item.Scalar = intact.Bool, value
	case int64:
		item.Kind, item.Scalar = intact.Integer, value
	case float64:
		item.Kind, item.Scalar = intact.Float, value
	case time.Time:
		item.Kind, item.Scalar = intact.DateTime, value
	case nil:
		item.Kind = intact.Null
	default:
		return fmt.Errorf("%w: YAML type %T at line %d", intact.ErrUnsupported, v, s.Location.Start.Line)
	}
	return nil
}

func (p *projection) sequence(item *core.Item, seq yamldoc.Sequence, n yamldoc.Node, block bool) error {
	children, err := seq.Items()
	if err != nil {
		return fmt.Errorf("YAML sequence: %w", err)
	}
	item.Children = make([]*core.Item, len(children))
	for i, child := range children {
		item.Children[i], err = p.read(child)
		if err != nil {
			return err
		}
		site, err := itemSite(p.src, n, block, i, child)
		p.extent(item.Children[i], site, err)
	}
	return nil
}

// extent sets the entry extent of x from the comments that x and its children
// own. When they are ambiguous, Comments fails too, and the extent stays
// unknown. An alias shares the children of its anchor, which lie elsewhere.
func (p *projection) extent(x *core.Item, site commentSite, err error) {
	if err != nil {
		return
	}
	if len(site.text.Head) != 0 || site.text.Line != "" || len(site.text.Foot) != 0 {
		x.Meta = site.text
	}
	inner := 0
	if site.value.Kind != yamldoc.KindAlias {
		for _, child := range x.Children {
			if child.To <= child.From {
				return // its comments can lie past the value
			}
			inner = max(inner, child.To)
		}
	}
	x.From, x.To = site.extent(p.src, inner)
}

func (p *projection) addAnchor(span yamldoc.Span, item *core.Item, size int) {
	if p.anchors == nil {
		p.anchors = make(map[yamldoc.Span]anchor)
	}
	p.anchors[span] = anchor{item, size}
}

func (p *projection) mapping(item *core.Item, m yamldoc.Mapping) error {
	entries, err := m.Entries()
	if err != nil {
		return fmt.Errorf("YAML mapping: %w", err)
	}
	item.Keys = make([]string, len(entries))
	item.Children = make([]*core.Item, len(entries))
	seen := make(map[string]bool, len(entries))
	for i, entry := range entries {
		s, err := entry.Key.Syntax()
		if err != nil {
			return fmt.Errorf("YAML key: %w", err)
		}
		key, err := p.key(entry.Key, s)
		if err != nil {
			return err
		}
		if seen[key] {
			return fmt.Errorf("duplicate YAML key %q at line %d", key, s.Location.Start.Line)
		}
		seen[key] = true
		if s.Anchor != "" {
			p.addAnchor(s.Location.Span, &core.Item{Kind: intact.String, Scalar: key}, 1)
		}
		item.Keys[i] = key
		item.Children[i], err = p.read(entry.Value)
		if err != nil {
			return err
		}
		site, err := entrySite(p.src, entry, entry.Value)
		p.extent(item.Children[i], site, err)
	}
	return nil
}

// key reads a string key. An alias key uses the string of its anchor.
func (p *projection) key(n yamldoc.Node, s yamldoc.SyntaxInfo) (string, error) {
	if s.Kind == yamldoc.KindAlias {
		a, err := p.target(n, s)
		if err != nil {
			return "", err
		}
		if key, ok := a.item.Scalar.(string); ok && a.item.Kind == intact.String {
			return key, nil
		}
	} else if key, err := n.String(); err == nil {
		return key, nil
	}
	return "", fmt.Errorf("%w: expected string key at line %d", intact.ErrUnsupported, s.Location.Start.Line)
}

// keyName returns the string of a mapping key. An alias key gives the string of its anchor.
func keyName(key yamldoc.Node) (string, error) {
	s, err := key.Syntax()
	if err != nil {
		return "", wrap("key syntax", err)
	}
	var name string
	if s.Kind != yamldoc.KindAlias {
		name, err = key.String()
		return name, wrap("key", err)
	}
	hop, err := key.AliasTarget()
	if err != nil {
		return "", wrap("alias key", err)
	}
	name, err = hop.Target.String()
	return name, wrap("alias key", err)
}

func step(part any) yamldoc.Step {
	if i, ok := part.(int); ok {
		return yamldoc.IndexStep(i)
	}
	return yamldoc.StringStep(part.(string))
}

// Literal steps deliberately stop at aliases. Selecting their projected
// descendants for a write must never silently select the anchor instead.
func selectNode(s yamldoc.Snapshot, path []any) (yamldoc.Node, error) {
	doc, err := s.Document(0)
	if err != nil {
		return yamldoc.Node{}, wrap("document", err)
	}
	n, err := doc.Root()
	if err != nil {
		return yamldoc.Node{}, wrap("root", err)
	}
	for _, part := range path {
		n, err = n.Get(step(part))
		if err != nil {
			return yamldoc.Node{}, wrap("get", err)
		}
	}
	return n, nil
}

func findEntry(parent yamldoc.Node, key string) (yamldoc.Entry, error) {
	entries, err := parent.Entries()
	if err != nil {
		return yamldoc.Entry{}, wrap("entries", err)
	}
	for _, e := range entries {
		name, err := keyName(e.Key)
		if err != nil {
			return yamldoc.Entry{}, err
		}
		if name == key {
			return e, nil
		}
	}
	return yamldoc.Entry{}, intact.ErrNotFound
}

func (backend) Apply(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	if c.Op == core.OpComments {
		return editComments(src, root, c)
	}
	// The core can still hold this revision after a failed batch or encoding
	// conversion. Never publish edits on the file behind its snapshot.
	m, _ := root.Meta.(*meta)
	if m != nil {
		if err := m.guard(c); err != nil {
			return nil, err
		}
	}
	times, err := wantTimes(c.Value)
	if err != nil {
		return nil, err
	}
	file, err := yamldoc.Parse(src, yamldoc.Options{})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", intact.ErrSyntax, err)
	}
	err = file.Edit(func(tx *yamldoc.Transaction) error {
		if m == nil {
			if len(c.Path) == 0 {
				return tx.CreateDocument(c.Value)
			}
			return tx.CreateDocument(map[string]any{c.Path[0].(string): c.Value})
		}
		return applyChange(tx, c)
	})
	if err != nil {
		return nil, fmt.Errorf("%w: YAML edit: %w", intact.ErrUnsupported, err)
	}
	out, err := file.Snapshot().Bytes()
	if err != nil {
		return nil, fmt.Errorf("%w: YAML bytes: %w", intact.ErrUnsupported, err)
	}
	if len(times) == 0 {
		return out, nil
	}
	return setOffsets(out, written(c, m == nil), times)
}

// written returns the path of the value that c writes.
func written(c core.Change, created bool) []any {
	switch {
	case created:
		return c.Path[:min(len(c.Path), 1)]
	case c.Op == core.OpInsert && c.Target != nil:
		return append(slices.Clip(c.Path), c.Index)
	default:
		return c.Path
	}
}

// guard rejects a change of a referenced anchor or of a node in it, because
// the change also changes all its aliases. Comment changes stay possible.
func (m *meta) guard(c core.Change) error {
	if len(m.pinned) == 0 {
		return nil
	}
	path := c.Path
	if c.Op == core.OpRename || c.Target == nil {
		path = path[:len(path)-1]
	}
	n, err := selectNode(m.snapshot, nil)
	if err != nil {
		return err
	}
	if err = m.check(n); err != nil {
		return err
	}
	for _, part := range path {
		if n, err = n.Get(step(part)); err != nil {
			return wrap("get", err)
		}
		if err = m.check(n); err != nil {
			return err
		}
	}
	if c.Op != core.OpRename {
		return nil
	}
	entry, err := findEntry(n, c.Path[len(path)].(string))
	if err != nil {
		return err
	}
	return m.check(entry.Key)
}

func (m *meta) check(n yamldoc.Node) error {
	s, err := n.Syntax()
	if err != nil {
		return wrap("syntax", err)
	}
	if m.pinned[s.Location.Span] {
		return fmt.Errorf("%w: anchor %q has aliases", intact.ErrUnsupported, s.Anchor)
	}
	return nil
}

func applyChange(tx *yamldoc.Transaction, c core.Change) error {
	s, err := tx.Snapshot()
	if err != nil {
		return wrap("snapshot", err)
	}
	if c.Op == core.OpDelete || c.Op == core.OpRename || c.Target == nil {
		last := len(c.Path) - 1
		var parent yamldoc.Node
		parent, err = selectNode(s, c.Path[:last])
		if err != nil {
			return err
		}
		part := c.Path[last]
		switch c.Op {
		case core.OpDelete:
			return wrap("remove", tx.Remove(parent, step(part)))
		case core.OpRename:
			return rename(tx, parent, part.(string), c.Name)
		default:
			return wrap("insert", tx.Insert(parent, step(part), c.Value))
		}
	}
	target, err := selectNode(s, c.Path)
	if err != nil {
		return err
	}
	info, err := target.Syntax()
	if err != nil {
		return wrap("syntax", err)
	}
	if info.Kind == yamldoc.KindAlias {
		return fmt.Errorf("cannot write through alias %q", info.Alias)
	}
	if c.Op == core.OpInsert {
		return wrap("insert", tx.Insert(target, yamldoc.IndexStep(c.Index), c.Value))
	}
	return wrap("replace", tx.Replace(target, c.Value))
}

// rename replaces a key. An alias key cannot change without its anchor.
func rename(tx *yamldoc.Transaction, parent yamldoc.Node, key, name string) error {
	entry, err := findEntry(parent, key)
	if err != nil {
		return err
	}
	s, err := entry.Key.Syntax()
	if err != nil {
		return wrap("key syntax", err)
	}
	if s.Kind == yamldoc.KindAlias {
		return fmt.Errorf("%w: alias key %q", intact.ErrUnsupported, s.Alias)
	}
	return wrap("rename", tx.Replace(entry.Key, name))
}
