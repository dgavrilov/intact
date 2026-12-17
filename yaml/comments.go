package yaml

import (
	"bytes"
	"fmt"
	"slices"

	"gitlab.com/phpboyscout/go/yamldoc"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// yamldoc classifies comments and moves existing occurrences, but cannot
// author comment text. Use its ownership and exact marker spans for patches.
type commentSite struct {
	text       intact.Comments
	head, foot []yamldoc.Span
	line       yamldoc.Span
	start      int // key, sequence dash, or document root
	value      yamldoc.SyntaxInfo
}

func (backend) Comments(src []byte, root *core.Item, path []any, item *core.Item) (intact.Comments, error) {
	if root.Meta == nil {
		site, err := streamFoot(src)
		if err != nil {
			return intact.Comments{}, fmt.Errorf("%w: YAML comments: %w", intact.ErrUnsupported, err)
		}
		return site.text, nil
	}
	m := root.Meta.(*meta)
	// Descendants of aliases share items with their anchors. Resolve those
	// paths literally rather than exposing the anchor's comments.
	if len(path) != 0 && (len(m.pinned) == 0 || len(path) == 1) && item.To > item.From {
		text, _ := item.Meta.(intact.Comments)
		return text, nil
	}
	site, err := locateComments(src, m.snapshot, path)
	if err != nil {
		return intact.Comments{}, fmt.Errorf("%w: YAML comments: %w", intact.ErrUnsupported, err)
	}
	return site.text, nil
}

// streamFoot finds the comments of a stream without a document. The last
// block of full-line comments is the foot of the empty root.
func streamFoot(src []byte) (commentSite, error) {
	var site commentSite
	file, err := yamldoc.Parse(src, yamldoc.Options{})
	if err != nil {
		return site, wrap("parse", err)
	}
	comments, err := file.Snapshot().Comments()
	if err != nil {
		return site, wrap("stream comments", err)
	}
	for _, c := range comments {
		loc, err := c.Location()
		if err != nil {
			return site, wrap("comment location", err)
		}
		start := lineStart(src, loc.Span.Start)
		if len(bytes.TrimSpace(src[start:loc.Span.Start])) != 0 {
			continue // after a document marker
		}
		if len(site.foot) > 0 && afterLine(src, site.foot[len(site.foot)-1].End) != start {
			site.foot, site.text.Foot = nil, nil
		}
		site.foot = append(site.foot, loc.Span)
		site.text.Foot = append(site.text.Foot, commentText(src, loc.Span))
	}
	return site, nil
}

// editStream changes the foot of a stream without a document.
func editStream(src []byte, want intact.Comments) ([]byte, error) {
	site, err := streamFoot(src)
	if err != nil {
		return nil, fmt.Errorf("%w: YAML comments: %w", intact.ErrUnsupported, err)
	}
	if len(want.Head) != 0 || want.Line != "" {
		return nil, fmt.Errorf("%w: a stream without a document has only a foot comment", intact.ErrUnsupported)
	}
	var out []byte
	if len(src) == 0 {
		for _, line := range want.Foot {
			out = append(appendComment(out, nil, line), '\n')
		}
	} else {
		var cursor int
		out, cursor = replaceBlock(src, nil, 0, len(src), nil, site.foot, want.Foot, true)
		out = append(out, src[cursor:]...)
	}
	got, err := streamFoot(out)
	if err != nil || !slices.Equal(got.text.Foot, want.Foot) {
		return nil, fmt.Errorf("%w: ambiguous YAML comment ownership", intact.ErrUnsupported)
	}
	return out, nil
}

func locateComments(src []byte, s yamldoc.Snapshot, path []any) (commentSite, error) {
	n, err := selectNode(s, path)
	if err != nil {
		return commentSite{}, err
	}
	if len(path) == 0 {
		owned, ownErr := documentComments(s)
		if ownErr != nil {
			return commentSite{}, ownErr
		}
		return newSite(src, n, -1, owned, false)
	}
	last := len(path) - 1
	parent, err := selectNode(s, path[:last])
	if err != nil {
		return commentSite{}, err
	}
	if index, ok := path[last].(int); ok {
		info, syntaxErr := parent.Syntax()
		if syntaxErr != nil {
			return commentSite{}, wrap("syntax", syntaxErr)
		}
		return itemSite(src, parent, info.Style == yamldoc.StyleBlock, index, n)
	}
	entry, err := findEntry(parent, path[last].(string))
	if err != nil {
		return commentSite{}, err
	}
	return entrySite(src, entry, n)
}

// entrySite collects the comments of a mapping entry with value n.
func entrySite(src []byte, entry yamldoc.Entry, n yamldoc.Node) (commentSite, error) {
	key, err := entry.Key.Syntax()
	if err != nil {
		return commentSite{}, wrap("key syntax", err)
	}
	owned, err := entry.Comments()
	if err != nil {
		return commentSite{}, wrap("entry comments", err)
	}
	return newSite(src, n, key.Location.Span.Start, owned, true)
}

// itemSite collects the comments of the sequence item n at index. A block
// item starts at its dash.
func itemSite(src []byte, parent yamldoc.Node, block bool, index int, n yamldoc.Node) (commentSite, error) {
	owned, err := parent.ItemComments(index)
	if err != nil {
		return commentSite{}, wrap("item comments", err)
	}
	if !block {
		return newSite(src, n, -1, owned, true)
	}
	info, err := n.Syntax()
	if err != nil {
		return commentSite{}, wrap("syntax", err)
	}
	dash, err := dashPosition(src, info.Location.Span.Start, owned)
	if err != nil {
		return commentSite{}, err
	}
	return newSite(src, n, dash, owned, true)
}

// newSite collects the owned comments of value n and its tail. start is the
// key or the sequence dash, or -1 for the value itself. A document root has
// no head comments.
func newSite(src []byte, n yamldoc.Node, start int, owned []yamldoc.Comment, hasHead bool) (commentSite, error) {
	var site commentSite
	var err error
	site.value, err = n.Syntax()
	if err != nil {
		return site, wrap("syntax", err)
	}
	site.start = site.value.Location.Span.Start
	if start >= 0 {
		site.start = start
	}
	for _, c := range owned {
		loc, err := c.Location()
		if err != nil {
			return site, wrap("comment location", err)
		}
		if err := site.addOwned(src, loc.Span, hasHead); err != nil {
			return site, err
		}
	}
	if site.value.Kind == yamldoc.KindMapping || site.value.Kind == yamldoc.KindSequence {
		if err := site.tailComments(src, n); err != nil {
			return site, err
		}
	}
	return site, nil
}

// extent returns the bytes of the entry or item: its head comment, the key
// or dash, the value with its line and foot comments, and the final line
// break. On a line of its own it starts at the indentation. inner is the end
// of the extents of its children, which can own comments after the value.
func (site commentSite) extent(src []byte, inner int) (from, to int) {
	from, to = site.start, max(site.start, site.value.Location.Span.End, inner)
	if len(site.head) > 0 {
		from = min(from, site.head[0].Start)
	}
	if site.line.End != 0 {
		from, to = min(from, site.line.Start), max(to, site.line.End)
	}
	if len(site.foot) > 0 {
		to = max(to, site.foot[len(site.foot)-1].End)
	}
	if prefix := bytes.TrimRight(src[:from], " \t"); len(prefix) > 0 && prefix[len(prefix)-1] == '?' {
		from = len(prefix) - 1 // explicit key indicator
	}
	if start := lineStart(src, from); len(bytes.TrimSpace(src[start:from])) == 0 {
		from = start
	}
	if end := lineEnd(src, to); lineStart(src, to) < to && len(bytes.TrimSpace(src[to:end])) == 0 {
		to = afterLine(src, end)
	}
	return from, to
}

// addOwned records an owned comment as a head or an inline comment.
// A root value has no head comments.
func (site *commentSite) addOwned(src []byte, span yamldoc.Span, hasHead bool) error {
	start := lineStart(src, span.Start)
	if len(bytes.TrimSpace(src[start:span.Start])) == 0 {
		if span.End <= site.start && hasHead {
			site.head = append(site.head, span)
			site.text.Head = append(site.text.Head, commentText(src, span))
		}
		return nil
	}
	if span.Start < site.start || start > site.value.Location.Span.End {
		return nil // document markers and directives
	}
	if site.line.End != 0 {
		return fmt.Errorf("multiple inline comments on one YAML value")
	}
	site.line = span
	site.text.Line = commentText(src, span)
	return nil
}

func documentComments(s yamldoc.Snapshot) ([]yamldoc.Comment, error) {
	doc, err := s.Document(0)
	if err != nil {
		return nil, wrap("document", err)
	}
	comments, err := doc.Comments()
	return comments, wrap("document comments", err)
}

// dashPosition finds the block sequence dash before the value at start.
// A dash can have its own inline comment before the value.
func dashPosition(src []byte, start int, comments []yamldoc.Comment) (int, error) {
	prefix := bytes.TrimRight(src[:start], " \t\r\n")
	for _, comment := range slices.Backward(comments) {
		loc, err := comment.Location()
		if err != nil {
			return 0, wrap("comment location", err)
		}
		if loc.Span.End == len(prefix) {
			prefix = bytes.TrimRight(src[:loc.Span.Start], " \t\r\n")
		}
	}
	if len(prefix) == 0 || prefix[len(prefix)-1] != '-' {
		return 0, fmt.Errorf("ambiguous sequence indicator")
	}
	return len(prefix) - 1, nil
}

func (site *commentSite) tailComments(src []byte, n yamldoc.Node) error {
	comments, err := n.Comments()
	if err != nil {
		return wrap("comments", err)
	}
	end := site.value.Location.Span.End
	for _, c := range comments {
		loc, err := c.Location()
		if err != nil {
			return wrap("comment location", err)
		}
		span := loc.Span
		start := lineStart(src, span.Start)
		if start < end || len(bytes.TrimSpace(src[start:span.Start])) != 0 {
			continue
		}
		// A blank line separates a section comment from the attached tail.
		if len(site.foot) > 0 && afterLine(src, site.foot[len(site.foot)-1].End) != start {
			site.foot, site.text.Foot = nil, nil
		}
		site.foot = append(site.foot, span)
		site.text.Foot = append(site.text.Foot, commentText(src, span))
	}
	return nil
}

func commentText(src []byte, span yamldoc.Span) string {
	return string(bytes.Trim(src[span.Start+1:span.End], " \t"))
}

func lineStart(src []byte, at int) int {
	return bytes.LastIndexAny(src[:at], "\r\n") + 1
}

func lineEnd(src []byte, at int) int {
	if i := bytes.IndexAny(src[at:], "\r\n"); i >= 0 {
		return at + i
	}
	return len(src)
}

func afterLine(src []byte, end int) int {
	if end < len(src) && src[end] == '\r' {
		end++
	}
	if end < len(src) && src[end] == '\n' {
		end++
	}
	return end
}

func breakStart(src []byte, at int) int {
	if at > 0 && src[at-1] == '\n' {
		at--
	}
	if at > 0 && src[at-1] == '\r' {
		at--
	}
	return at
}

func localBreak(src []byte, at int) []byte {
	end := lineEnd(src, at)
	if next := afterLine(src, end); next != end {
		return src[end:next]
	}
	if start := lineStart(src, at); start > 0 {
		return src[breakStart(src, start):start]
	}
	return []byte("\n")
}

func editComments(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	if root.Meta == nil {
		return editStream(src, c.Comments)
	}
	site, err := locateComments(src, root.Meta.(*meta).snapshot, c.Path)
	if err != nil {
		return nil, fmt.Errorf("%w: YAML comments: %w", intact.ErrUnsupported, err)
	}
	want := c.Comments
	p := commentPatch{src: src}
	if !slices.Equal(site.text.Head, want.Head) {
		if err := p.head(site, want.Head, len(c.Path) == 0); err != nil {
			return nil, err
		}
	}
	if site.text.Line != want.Line {
		if err := p.line(site, want.Line, len(c.Path) == 0); err != nil {
			return nil, err
		}
	}
	if !slices.Equal(site.text.Foot, want.Foot) {
		if err := p.foot(site, want.Foot); err != nil {
			return nil, err
		}
	}
	p.out = append(p.out, src[p.cursor:]...)
	if err := checkOwner(p.out, c.Path, want); err != nil {
		return nil, err
	}
	return p.out, nil
}

// commentPatch copies src to out up to cursor and adds replacements in order.
type commentPatch struct {
	src, out []byte
	cursor   int
}

func (p *commentPatch) head(site commentSite, lines []string, root bool) error {
	start := lineStart(p.src, site.start)
	indent := p.src[start:site.start]
	if root || len(bytes.TrimSpace(indent)) != 0 {
		return intact.ErrUnsupported
	}
	p.out, p.cursor = replaceBlock(p.src, p.out, p.cursor, start, indent, site.head, lines, false)
	return nil
}

func (p *commentPatch) line(site commentSite, text string, root bool) error {
	src, span := p.src, site.line
	if span.End == 0 {
		at, ok := site.inlinePosition(src, root)
		if !ok {
			return intact.ErrUnsupported
		}
		p.out = append(p.out, src[p.cursor:at]...)
		p.out = append(p.out, " # "...)
		p.out = append(p.out, text...)
		p.cursor = at
		return nil
	}
	if text == "" {
		span.Start = len(bytes.TrimRight(src[:span.Start], " \t"))
		p.out = append(p.out, src[p.cursor:span.Start]...)
	} else {
		p.out = append(p.out, src[p.cursor:span.Start]...)
		p.out = appendComment(p.out, src[span.Start:span.End], text)
	}
	p.cursor = span.End
	return nil
}

func (p *commentPatch) foot(site commentSite, lines []string) error {
	span := site.value.Location.Span
	indent := site.blockIndent(p.src)
	if len(site.foot) == 0 && (site.value.Style != yamldoc.StyleBlock || indent == nil) {
		return intact.ErrUnsupported
	}
	at := afterLine(p.src, lineEnd(p.src, breakStart(p.src, span.End)))
	if len(site.foot) == 0 {
		at = skipDeeperComments(p.src, at, len(indent))
	}
	p.out, p.cursor = replaceBlock(p.src, p.out, p.cursor, at, indent, site.foot, lines, true)
	return nil
}

// skipDeeperComments moves past full-line comments indented more than depth.
// They are foot comments of descendants, so a new foot goes after them.
func skipDeeperComments(src []byte, pos, depth int) int {
	for pos < len(src) {
		end := lineEnd(src, pos)
		body := bytes.TrimLeft(src[pos:end], " \t")
		if len(body) == 0 || body[0] != '#' || end-len(body)-pos <= depth {
			return pos
		}
		pos = afterLine(src, end)
	}
	return pos
}

// checkOwner parses out again. In compact collections a syntactically valid
// comment may still belong to another item. Require the candidate to report
// the requested owner.
func checkOwner(out []byte, path []any, want intact.Comments) error {
	file, err := yamldoc.Parse(out, yamldoc.Options{})
	if err != nil {
		return fmt.Errorf("%w: YAML comment placement: %w", intact.ErrUnsupported, err)
	}
	got, err := locateComments(out, file.Snapshot(), path)
	if err != nil || got.text.Line != want.Line ||
		!slices.Equal(got.text.Head, want.Head) || !slices.Equal(got.text.Foot, want.Foot) {
		return fmt.Errorf("%w: ambiguous YAML comment ownership", intact.ErrUnsupported)
	}
	return nil
}

func (site commentSite) blockIndent(src []byte) []byte {
	span := site.value.Location.Span
	if site.value.Anchor == "" && site.value.Tag == "" {
		indent := src[lineStart(src, span.Start):span.Start]
		if len(bytes.TrimSpace(indent)) == 0 {
			return indent
		}
		return nil
	}
	// The anchor or tag is on the introducing line, not at member indentation.
	for pos := afterLine(src, lineEnd(src, span.Start)); pos < span.End; {
		end := lineEnd(src, pos)
		content := bytes.TrimLeft(src[pos:end], " \t")
		if len(content) != 0 && content[0] != '#' {
			return src[pos : end-len(content)]
		}
		pos = afterLine(src, end)
	}
	return nil
}

func (site commentSite) inlinePosition(src []byte, root bool) (int, bool) {
	span := site.value.Location.Span
	switch site.value.Style {
	case yamldoc.StyleBlock:
		onSameLine := lineStart(src, site.start) == lineStart(src, span.Start)
		if root || onSameLine && site.value.Anchor == "" && site.value.Tag == "" {
			return 0, false
		}
		return lineEnd(src, site.start), true
	case yamldoc.StyleLiteral, yamldoc.StyleFolded:
		return lineEnd(src, span.Start), true
	default:
		end := lineEnd(src, span.End)
		if len(bytes.TrimSpace(src[span.End:end])) != 0 {
			return 0, false
		}
		return span.End, true
	}
}

func appendComment(out, marker []byte, text string) []byte {
	if len(marker) == 0 {
		out = append(out, "# "...)
		return append(out, text...)
	}
	prefix := len(marker) - len(bytes.TrimLeft(marker[1:], " \t"))
	end := len(bytes.TrimRight(marker[prefix:], " \t")) + prefix
	out = append(out, marker[:prefix]...)
	out = append(out, text...)
	return append(out, marker[end:]...)
}

func replaceBlock(
	src, out []byte, cursor, at int, indent []byte, old []yamldoc.Span, lines []string, tail bool,
) ([]byte, int) {
	start, end := at, at
	if len(old) != 0 {
		start = lineStart(src, old[0].Start)
		end = afterLine(src, old[len(old)-1].End)
	}
	noBreak := tail && end == len(src) && breakStart(src, end) == end
	if noBreak && len(lines) == 0 {
		start = breakStart(src, start)
	}
	out = append(out, src[cursor:start]...)
	eol := localBreak(src, start)
	if tail && len(old) == 0 && !noBreak {
		eol = src[breakStart(src, start):start]
	}
	if noBreak && len(old) == 0 {
		out = append(out, eol...)
	}
	for i, line := range lines {
		var marker []byte
		if len(old) > 0 {
			span := old[min(i, len(old)-1)]
			indent = src[lineStart(src, span.Start):span.Start]
			marker = src[span.Start:span.End]
			eol = localBreak(src, span.End)
		}
		out = append(out, indent...)
		out = appendComment(out, marker, line)
		if !noBreak || i != len(lines)-1 {
			out = append(out, eol...)
		}
	}
	return out, end
}
