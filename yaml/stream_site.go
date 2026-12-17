package yaml

import (
	"bytes"
	"slices"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
	"github.com/dgavrilov/intact/yaml/internal/parser"
)

type streamSite struct {
	alias, keyAnchor       *core.Item
	head, line, foot       []parser.Span
	key                    parser.Span
	aliasKey, pinned       bool
	flow, hasAnchors       bool
	entry, token, keyToken int
	tagged                 bool
}

func siteOf(item *core.Item) streamSite {
	info, _ := item.Meta.(*streamSite)
	if info == nil {
		return streamSite{}
	}
	return *info
}

func throughAlias(root *core.Item, path []any) bool {
	if !siteOf(root).hasAnchors {
		return false
	}
	_, crossed := walkPath(root, path, false)
	return crossed
}

// walkPath follows path from root. It reports true when the path goes into an
// alias, or with pinned, into an anchored node that an alias shares.
func walkPath(root *core.Item, path []any, pinned bool) (*core.Item, bool) {
	for _, part := range path {
		if site, _ := root.Meta.(*streamSite); site != nil && (site.alias != nil || pinned && site.pinned) {
			return root, true
		}
		switch k := part.(type) {
		case string:
			root = root.Children[slices.Index(root.Keys, k)]
		case int:
			root = root.Children[k]
		}
	}
	return root, false
}

func streamComments(src []byte, root *core.Item, path []any, item *core.Item) (intact.Comments, error) {
	if throughAlias(root, path) {
		return intact.Comments{}, intact.ErrUnsupported
	}
	site, ok := item.Meta.(*streamSite)
	if !ok {
		return intact.Comments{}, nil
	}
	if len(site.line) > 1 {
		return intact.Comments{}, intact.ErrUnsupported
	}
	text := func(s parser.Span) string {
		return string(bytes.Trim(src[s.Start+1:s.End], " \t"))
	}
	var c intact.Comments
	for _, span := range site.head {
		c.Head = append(c.Head, text(span))
	}
	if len(site.line) != 0 {
		c.Line = text(site.line[0])
	}
	for _, span := range site.foot {
		c.Foot = append(c.Foot, text(span))
	}
	return c, nil
}

func streamInfo(item *core.Item) *streamSite {
	if item.Meta == nil {
		item.Meta = new(streamSite)
	}
	return item.Meta.(*streamSite)
}

func setStreamFoot(src []byte, item *core.Item, spans []parser.Span) {
	for _, span := range spans {
		start := lineStart(src, span.Start)
		if len(bytes.TrimSpace(src[start:span.Start])) != 0 {
			continue
		}
		info := streamInfo(item)
		if n := len(info.foot); n != 0 && afterLine(src, info.foot[n-1].End) != start {
			info.foot = nil
		}
		info.foot = append(info.foot, span)
	}
}

// The event parser attaches trailing lines to the last scalar. A block
// owns the lines at its indentation; dedented lines travel up to its parent.
func (r *streamReader) moveFoot(parent, child *core.Item) {
	info, ok := child.Meta.(*streamSite)
	if !ok || len(info.foot) == 0 {
		return
	}
	n := 0
	if info.alias == nil && len(child.Children) != 0 {
		first := child.Children[0].From
		indent := len(r.src[first:]) - len(bytes.TrimLeft(r.src[first:], " \t"))
		for _, span := range info.foot {
			if span.Start-lineStart(r.src, span.Start) < indent {
				break
			}
			n++
		}
	}
	if n < len(info.foot) {
		setStreamFoot(r.src, parent, info.foot[n:])
		info.foot = info.foot[:n]
		child.To = r.extentEnd(child, info)
	}
}

// The scanner can attach an introducing line's inline comment to the
// first key instead of the collection. Document markers are not values.
func (r *streamReader) leadingComments(item *core.Item, depth int) {
	for _, group := range []*[]parser.Span{&r.event.HeadSpans, &r.event.LineSpans} {
		for len(*group) != 0 {
			span := (*group)[0]
			if span.Start >= r.event.StartMark.Offset || len(bytes.TrimSpace(r.src[lineStart(r.src, span.Start):span.Start])) == 0 {
				break
			}
			if depth > 1 {
				info := streamInfo(item)
				info.line = append(info.line, span)
			}
			*group = (*group)[1:]
		}
	}
}

func (r *streamReader) entryStart(item *core.Item, key, start *parser.Event, depth int) int {
	from := item.Start
	if key != nil {
		from = key.StartMark.Offset
		site := streamInfo(item)
		site.key = parser.Span{Start: from, End: key.EndMark.Offset}
		site.aliasKey = key.Type == parser.ALIAS_EVENT
		site.keyToken = max(from, key.ScalarOffset)
		site.head = key.HeadSpans
		site.line = append(site.line, key.LineSpans...)
		if prefix := bytes.TrimRight(r.src[:from], " \t"); bytes.HasSuffix(prefix, []byte("?")) {
			from = len(prefix) - 1
		}
		return from
	}
	if depth > 1 {
		prefix := bytes.TrimRight(r.src[:from], " \t\r\n")
		prefix = skipCommentSuffix(prefix, siteOf(item).line)
		prefix = skipCommentSuffix(prefix, start.HeadSpans)
		if bytes.HasSuffix(prefix, []byte("-")) {
			from = len(prefix) - 1
		}
	}
	return from
}

func skipCommentSuffix(prefix []byte, spans []parser.Span) []byte {
	for _, span := range slices.Backward(spans) {
		if span.End == len(prefix) {
			prefix = bytes.TrimRight(prefix[:span.Start], " \t\r\n")
		}
	}
	return prefix
}

func (r *streamReader) locate(item *core.Item, key, start *parser.Event, depth int) {
	from := r.entryStart(item, key, start, depth)
	site := streamInfo(item)
	site.entry = from
	site.tagged = len(start.Tag) != 0
	site.token = max(item.Start, start.ScalarOffset)
	if site.flow && (len(start.Anchor) != 0 || site.tagged) {
		site.token = start.EndMark.Offset - 1
	}
	for _, span := range start.HeadSpans {
		if span.Start >= from {
			if lineStart(r.src, span.Start) <= from {
				site.line = append(site.line, span)
			}
		} else if depth > 1 {
			site.head = append(site.head, span)
		}
	}
	r.attach(item, start)
	if start.Type == parser.MAPPING_START_EVENT || start.Type == parser.SEQUENCE_START_EVENT {
		r.attach(item, &r.event)
	}
	if len(site.head) != 0 {
		from = min(from, site.head[0].Start)
	}
	pos := len(bytes.TrimRight(r.src[:from], " \t"))
	if pos == 0 || r.src[pos-1] == '\r' || r.src[pos-1] == '\n' {
		from = pos
	}
	item.From, item.To = from, r.extentEnd(item, site)
}

func (r *streamReader) attach(item *core.Item, e *parser.Event) {
	if len(e.LineSpans) != 0 {
		info := streamInfo(item)
		info.line = append(info.line, e.LineSpans...)
	}
	setStreamFoot(r.src, item, e.FootSpans)
}

func (r *streamReader) extentEnd(item *core.Item, info *streamSite) int {
	to := item.End
	if info != nil {
		for _, span := range info.line {
			to = max(to, span.End)
		}
		if n := len(info.foot); n > 0 {
			to = max(to, info.foot[n-1].End)
		}
	}
	if n := len(item.Children); n > 0 && (info == nil || info.alias == nil) {
		to = max(to, item.Children[n-1].To)
	}
	if to > 0 && r.src[to-1] != '\n' && r.src[to-1] != '\r' {
		end := to
		for end < len(r.src) && (r.src[end] == ' ' || r.src[end] == '\t') {
			end++
		}
		if end == len(r.src) || r.src[end] == '\n' || r.src[end] == '\r' {
			to = afterLine(r.src, end)
		}
	}
	return to
}
