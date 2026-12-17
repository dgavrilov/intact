package yaml

import (
	"bytes"
	"fmt"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/yaml/internal/parser"
)

const (
	maxStreamDepth = 256
	maxStreamNodes = 100_000
	maxStreamBytes = 64 << 20
)

type streamReader struct {
	parser    parser.Parser
	event     parser.Event
	src       []byte
	anchors   map[string]*streamAnchor
	remaining int
}

type streamAnchor struct {
	item         *core.Item
	size, height int
}

// readStream projects the first document and checks the rest of the stream
// for syntax errors without retaining its events.
func readStream(src []byte) (*core.Item, error) {
	if bytes.IndexByte(src, 0) >= 0 {
		return nil, fmt.Errorf("NUL in YAML source")
	}
	if len(src) > maxStreamBytes {
		return nil, fmt.Errorf("%w: YAML stream too large", intact.ErrUnsupported)
	}
	r := streamReader{parser: parser.NewParser(), src: src, remaining: maxStreamNodes}
	r.parser.SetInputString(src)
	// Consume stream start and the first document boundary.
	for range 2 {
		if err := r.next(); err != nil {
			return nil, err
		}
	}
	if r.event.Type == parser.STREAM_END_EVENT {
		root := &core.Item{Kind: intact.Object, Start: -1, End: -1}
		setStreamFoot(src, root, r.event.HeadSpans)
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
	setStreamFoot(src, root, first)
	setStreamFoot(src, root, second)
	if len(r.anchors) != 0 {
		streamInfo(root).hasAnchors = true
	}
	info, _ := root.Meta.(*streamSite)
	root.To = r.extentEnd(root, info)
	for r.event.Type != parser.STREAM_END_EVENT {
		if err := r.next(); err != nil {
			return nil, err
		}
	}
	return root, nil
}

func (r *streamReader) next() error {
	if err := r.parser.Parse(&r.event); err != nil {
		return fmt.Errorf("YAML: %w", err)
	}
	return nil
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
	a := r.anchors[string(r.event.Anchor)]
	if a == nil {
		return nil, fmt.Errorf("line %d: unbound alias %q", r.event.StartMark.Line, r.event.Anchor)
	}
	if a.item == nil {
		return nil, fmt.Errorf("%w: recursive alias %q", intact.ErrUnsupported, r.event.Anchor)
	}
	if a.size > r.remaining || depth+a.height-1 > maxStreamDepth {
		return nil, fmt.Errorf("%w: expanded YAML alias too large", intact.ErrUnsupported)
	}
	r.remaining -= a.size
	streamInfo(a.item).pinned = true
	return a, nil
}

func (r *streamReader) node(depth int, key *parser.Event) (*core.Item, int, error) {
	if r.remaining == 0 || depth > maxStreamDepth {
		return nil, 0, fmt.Errorf("%w: YAML tree exceeds limits", intact.ErrUnsupported)
	}
	e := r.event
	item := &core.Item{Start: e.StartMark.Offset, End: e.EndMark.Offset}
	height := 1
	if e.Type == parser.ALIAS_EVENT {
		a, err := r.target(depth)
		if err != nil {
			return nil, 0, err
		}
		item.Kind, item.Scalar = a.item.Kind, a.item.Scalar
		item.Keys, item.Children = a.item.Keys, a.item.Children
		streamInfo(item).alias = a.item
		r.locate(item, key, &e, depth)
		return item, a.height, nil
	}
	before := r.remaining
	r.remaining--
	a := r.reserve(e.Anchor)
	var err error
	if e.Type == parser.SCALAR_EVENT {
		item.Kind, item.Scalar, err = scalarValue(&e)
	} else {
		height, err = r.collection(item, depth)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("line %d: %w", e.StartMark.Line, err)
	}
	if a != nil {
		*a = streamAnchor{item: item, size: before - r.remaining, height: height}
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
		return 0, fmt.Errorf("%w: YAML %s with tag %q", intact.ErrUnsupported, tag, t)
	}
	item.Kind = kind
	flow := r.event.Style == flowStyle
	streamInfo(item).flow = flow
	seen := make(map[string]bool)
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
			setStreamFoot(r.src, item, r.event.FootSpans)
			continue
		}
		if len(item.Children) == 0 && mapping && !flow {
			r.leadingComments(item, depth)
		}
		child, h, err := r.child(item, seen, depth+1)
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

func (r *streamReader) child(parent *core.Item, seen map[string]bool, depth int) (*core.Item, int, error) {
	if parent.Kind == intact.Array {
		return r.node(depth, nil)
	}
	key := r.event
	name, err := r.key(depth)
	if err != nil {
		return nil, 0, err
	}
	if seen[name] {
		return nil, 0, fmt.Errorf("duplicate YAML key %q at line %d", name, key.StartMark.Line)
	}
	seen[name] = true
	parent.Keys = append(parent.Keys, name)
	var keyAnchor *core.Item
	if key.Type == parser.SCALAR_EVENT && len(key.Anchor) != 0 {
		keyAnchor = r.anchors[string(key.Anchor)].item
	}
	if err = r.next(); err != nil {
		return nil, 0, err
	}
	child, height, err := r.node(depth, &key)
	if err == nil && keyAnchor != nil {
		streamInfo(child).keyAnchor = keyAnchor
	}
	return child, height, err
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
			return "", err
		}
		if kind == intact.String {
			if a := r.reserve(e.Anchor); a != nil {
				a.item = &core.Item{Kind: kind, Scalar: v, Start: e.StartMark.Offset, End: e.EndMark.Offset}
				a.size, a.height = 1, 1
			}
			return v.(string), nil
		}
	}
	return "", fmt.Errorf("%w: non-string YAML key at line %d", intact.ErrUnsupported, e.StartMark.Line)
}
