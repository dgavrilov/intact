package yaml

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/yaml/internal/parser"
)

const (
	// YAML counts the root as level one.
	maxStreamDepth = core.MaxDepth + 1
	// Aliases can add this many values or one value per source byte,
	// whichever is greater.
	minAliasBudget = 100_000
	// Smaller mappings find duplicate keys by a linear search.
	keyIndexMin = 16
	chunkSize   = 64
)

type streamReader struct {
	parser  parser.Parser
	event   parser.Event
	src     []byte
	anchors map[string]*streamAnchor
	items   []core.Item
	sites   []streamSite
	// values counts the values read so far, including the values of aliases.
	values, aliasBudget int
}

type streamAnchor struct {
	item         *core.Item
	size, height int
}

// readStream projects the first document and checks the rest of the stream
// for syntax errors without retaining its events.
func readStream(src []byte) (*core.Item, error) {
	if i := bytes.IndexByte(src, 0); i >= 0 {
		return nil, errorAt(src, i, errors.New("NUL character"))
	}
	r := streamReader{parser: parser.NewParser(), src: src, aliasBudget: max(minAliasBudget, len(src))}
	r.parser.SetInputString(src)
	// Consume stream start and the first document boundary.
	for range 2 {
		if err := r.next(); err != nil {
			return nil, err
		}
	}
	if r.event.Type == parser.STREAM_END_EVENT {
		root := r.newItem()
		root.Kind, root.Start, root.End = intact.Object, -1, -1
		r.setFoot(root, r.event.HeadSpans)
		return root, nil
	}
	if err := r.next(); err != nil {
		return nil, err
	}
	root, _, err := r.node(1, nil)
	if err != nil {
		return nil, err
	}
	if err := r.next(); err != nil {
		return nil, err
	}
	// The document end can hold trailing comment blocks in both lists.
	first, second := r.event.FootSpans, r.event.HeadSpans
	if len(first) != 0 && len(second) != 0 && second[0].Start < first[0].Start {
		first, second = second, first
	}
	r.setFoot(root, first)
	r.setFoot(root, second)
	if len(r.anchors) != 0 {
		r.info(root).hasAnchors = true
	}
	info, _ := root.Meta.(*streamSite)
	root.To = r.extentEnd(root, info)
	documents := 1
	for r.event.Type != parser.STREAM_END_EVENT {
		if err := r.next(); err != nil {
			return nil, err
		}
		if r.event.Type == parser.DOCUMENT_START_EVENT {
			documents++
		}
	}
	r.info(root).documents = documents
	return root, nil
}

// errorAt reports err at the one-based line and column of offset.
// Columns count Unicode code points.
func errorAt(src []byte, offset int, err error) error {
	start := lineStart(src, offset)
	line := 1
	for i, b := range src[:start] {
		if b == '\n' || b == '\r' && (i+1 == len(src) || src[i+1] != '\n') {
			line++
		}
	}
	column := 1 + utf8.RuneCount(src[start:offset])
	return fmt.Errorf("YAML: line %d, column %d: %w", line, column, err)
}

func (r *streamReader) errorAt(offset int, err error) error { return errorAt(r.src, offset, err) }

func (r *streamReader) next() error {
	err := r.parser.Parse(&r.event)
	if err == nil {
		return nil
	}
	var e *parser.LoadError
	if !errors.As(err, &e) {
		return fmt.Errorf("YAML: %w", err)
	}
	message := e.Message
	if e.ContextMsg != "" {
		message = e.ContextMsg + ": " + message
	}
	return r.errorAt(e.Mark.Offset, errors.New(message))
}

func (r *streamReader) newItem() *core.Item {
	if len(r.items) == 0 {
		r.items = make([]core.Item, chunkSize)
	}
	item := &r.items[0]
	r.items = r.items[1:]
	return item
}

func (r *streamReader) info(item *core.Item) *streamSite {
	if site, ok := item.Meta.(*streamSite); ok {
		return site
	}
	if len(r.sites) == 0 {
		r.sites = make([]streamSite, chunkSize)
	}
	site := &r.sites[0]
	r.sites = r.sites[1:]
	item.Meta = site
	return site
}

// Reserve the name before descending. A recursive reference cannot fall
// through to an older anchor with the same name.
func (r *streamReader) reserve(name []byte) *streamAnchor {
	if len(name) == 0 {
		return nil
	}
	if r.anchors == nil {
		r.anchors = make(map[string]*streamAnchor)
	}
	a := new(streamAnchor)
	r.anchors[string(name)] = a
	return a
}

func (r *streamReader) target(depth int) (*streamAnchor, error) {
	e := &r.event
	a := r.anchors[string(e.Anchor)]
	if a == nil {
		return nil, r.errorAt(e.StartMark.Offset, fmt.Errorf("unknown anchor %q", e.Anchor))
	}
	if a.item == nil {
		return nil, r.errorAt(e.StartMark.Offset, fmt.Errorf("%w: recursive alias %q", intact.ErrUnsupported, e.Anchor))
	}
	if a.size > r.aliasBudget || depth+a.height-1 > maxStreamDepth {
		return nil, r.errorAt(e.StartMark.Offset, fmt.Errorf("%w: alias expansion exceeds limits", intact.ErrUnsupported))
	}
	r.aliasBudget -= a.size
	r.values += a.size
	r.info(a.item).pinned = true
	return a, nil
}

func (r *streamReader) node(depth int, key *parser.Event) (*core.Item, int, error) {
	e := r.event
	if depth > maxStreamDepth {
		return nil, 0, r.errorAt(e.StartMark.Offset, fmt.Errorf("%w: tree exceeds depth limit", intact.ErrUnsupported))
	}
	item := r.newItem()
	item.Start, item.End = e.StartMark.Offset, e.EndMark.Offset
	height := 1
	if e.Type == parser.ALIAS_EVENT {
		a, err := r.target(depth)
		if err != nil {
			return nil, 0, err
		}
		item.Kind, item.Scalar = a.item.Kind, a.item.Scalar
		item.Keys, item.Children = a.item.Keys, a.item.Children
		r.info(item).alias = a.item
		r.locate(item, key, &e, depth)
		return item, a.height, nil
	}
	before := r.values
	r.values++
	a := r.reserve(e.Anchor)
	if e.Type == parser.SCALAR_EVENT {
		var err error
		if item.Kind, item.Scalar, err = scalarValue(&e); err != nil {
			return nil, 0, r.errorAt(e.StartMark.Offset, err)
		}
	} else {
		var err error
		if height, err = r.collection(item, depth); err != nil {
			return nil, 0, err
		}
	}
	if a != nil {
		*a = streamAnchor{item: item, size: r.values - before, height: height}
	}
	r.locate(item, key, &e, depth)
	return item, height, nil
}

func (r *streamReader) collection(item *core.Item, depth int) (int, error) {
	mapping := r.event.Type == parser.MAPPING_START_EVENT
	kind, tag, flowStyle := intact.Array, "seq", parser.Style(parser.FLOW_SEQUENCE_STYLE)
	if mapping {
		kind, tag, flowStyle = intact.Object, "map", parser.Style(parser.FLOW_MAPPING_STYLE)
	}
	if t := string(r.event.Tag); t != "" && t != "!" && t != yamlTag+tag {
		return 0, r.errorAt(r.event.StartMark.Offset, fmt.Errorf("%w: %s with tag %q", intact.ErrUnsupported, tag, t))
	}
	item.Kind = kind
	flow := r.event.Style == flowStyle
	r.info(item).flow = flow
	var seen map[string]struct{}
	height := 1
	for {
		if err := r.next(); err != nil {
			return 0, err
		}
		switch r.event.Type {
		case parser.MAPPING_END_EVENT, parser.SEQUENCE_END_EVENT:
			if flow {
				item.End = r.event.EndMark.Offset
			}
			return height, nil
		case parser.TAIL_COMMENT_EVENT:
			r.setFoot(item, r.event.FootSpans)
			continue
		}
		if len(item.Children) == 0 && mapping && !flow {
			r.leadingComments(item, depth)
		}
		child, h, err := r.child(item, &seen, depth+1)
		if err != nil {
			return 0, err
		}
		height = max(height, h+1)
		item.Children = append(item.Children, child)
		item.End = child.End
		if !flow {
			r.moveFoot(item, child)
		}
	}
}

func (r *streamReader) child(parent *core.Item, seen *map[string]struct{}, depth int) (*core.Item, int, error) {
	if parent.Kind == intact.Array {
		return r.node(depth, nil)
	}
	key := r.event
	name, err := r.key(depth)
	if err != nil {
		return nil, 0, err
	}
	if !addKey(parent, seen, name) {
		return nil, 0, r.errorAt(key.StartMark.Offset, fmt.Errorf("duplicate key %q", name))
	}
	var keyAnchor *core.Item
	if key.Type == parser.SCALAR_EVENT && len(key.Anchor) != 0 {
		keyAnchor = r.anchors[string(key.Anchor)].item
	}
	if err = r.next(); err != nil {
		return nil, 0, err
	}
	child, height, err := r.node(depth, &key)
	if err == nil && keyAnchor != nil {
		r.info(child).keyAnchor = keyAnchor
	}
	return child, height, err
}

// addKey appends name to the keys of parent. It reports false for a duplicate.
func addKey(parent *core.Item, seen *map[string]struct{}, name string) bool {
	if *seen == nil {
		if len(parent.Keys) < keyIndexMin {
			if slices.Contains(parent.Keys, name) {
				return false
			}
			parent.Keys = append(parent.Keys, name)
			return true
		}
		*seen = make(map[string]struct{}, 2*len(parent.Keys))
		for _, k := range parent.Keys {
			(*seen)[k] = struct{}{}
		}
	}
	if _, ok := (*seen)[name]; ok {
		return false
	}
	(*seen)[name] = struct{}{}
	parent.Keys = append(parent.Keys, name)
	return true
}

func (r *streamReader) key(depth int) (string, error) {
	e := &r.event
	if e.Type == parser.ALIAS_EVENT {
		a, err := r.target(depth)
		if err != nil {
			return "", err
		}
		if a.item.Kind == intact.String {
			return a.item.Scalar.(string), nil
		}
	}
	if e.Type == parser.SCALAR_EVENT {
		kind, v, err := scalarValue(e)
		if err != nil {
			return "", r.errorAt(e.StartMark.Offset, err)
		}
		if kind == intact.String {
			if a := r.reserve(e.Anchor); a != nil {
				a.item = r.newItem()
				a.item.Kind, a.item.Scalar = kind, v
				a.item.Start, a.item.End = e.StartMark.Offset, e.EndMark.Offset
				a.size, a.height = 1, 1
			}
			return v.(string), nil
		}
	}
	return "", r.errorAt(e.StartMark.Offset, fmt.Errorf("%w: key is not a string", intact.ErrUnsupported))
}
