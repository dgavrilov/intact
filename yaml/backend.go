package yaml

import (
	"bytes"
	"slices"
	"strings"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

type streamBackend struct{}

func (streamBackend) Parse(src []byte) (*core.Item, error) { return readStream(src) }

func (streamBackend) Comments(src []byte, root *core.Item, path []any, item *core.Item) (intact.Comments, error) {
	return streamComments(src, root, path, item)
}

func (streamBackend) Apply(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	if c.Op == core.OpComments {
		return patchComments(src, root, c)
	}
	if _, err := wantTimes(c.Value); err != nil {
		return nil, err
	}
	if root.Start < 0 {
		return createDocument(src, c)
	}
	if !editable(root, c) {
		return nil, intact.ErrUnsupported
	}
	switch {
	case c.Op == core.OpRename:
		site := siteOf(c.Target)
		if site.aliasKey {
			return nil, intact.ErrUnsupported
		}
		key, err := appendYAML(nil, c.Name, quoteStyle(src[site.keyToken:site.key.End]))
		if err != nil {
			return nil, err
		}
		return core.Splice(src, site.keyToken, site.key.End, key), nil
	case c.Op == core.OpSet && c.Target != nil:
		return replaceValue(src, c.Target, c.Value)
	default:
		return editCollection(src, c)
	}
}

// A rename touches the key, not its value. Deleting an alias removes the
// reference itself; editing through it would modify the anchor instead.
func editable(root *core.Item, c core.Change) bool {
	if !siteOf(root).hasAnchors {
		return true
	}
	if c.Target != nil && (c.Op == core.OpDelete || c.Op == core.OpRename) {
		if k := siteOf(c.Target).keyAnchor; k != nil && siteOf(k).pinned {
			return false
		}
	}
	path := c.Path
	if c.Target == nil || c.Op == core.OpRename || c.Op == core.OpDelete {
		path = path[:len(path)-1]
	}
	if c.Op == core.OpDelete && siteOf(c.Target).pinned {
		return false
	}
	for _, part := range path {
		if site := siteOf(root); site.alias != nil || site.pinned {
			return false
		}
		switch k := part.(type) {
		case string:
			root = root.Children[slices.Index(root.Keys, k)]
		case int:
			root = root.Children[k]
		}
	}
	site := siteOf(root)
	return site.alias == nil && !site.pinned
}

func createDocument(src []byte, c core.Change) ([]byte, error) {
	eol := localBreak(src, len(src))
	out := bytes.Clone(src)
	if len(src) != 0 {
		if breakStart(src, len(src)) == len(src) {
			out = append(out, eol...)
		}
		out = append(out, "---"...)
		out = append(out, eol...)
	}
	if len(c.Path) == 0 {
		return appendYAML(out, c.Value, 0)
	}
	out = appendString(out, c.Path[0].(string), 0)
	return appendBlockYAML(append(out, ':'), c.Value, []byte("  "), eol)
}

func quoteStyle(raw []byte) byte {
	if len(raw) != 0 && (raw[0] == '\'' || raw[0] == '"') {
		return raw[0]
	}
	return 0
}

func replaceValue(src []byte, target *core.Item, value any) ([]byte, error) {
	site := siteOf(target)
	from, to := site.token, target.End
	if !site.flow && len(target.Children) > 0 {
		first := target.Children[0]
		from = siteOf(first).entry
		to = breakStart(src, to)
		if isNonemptyCollection(value) {
			return replaceCollection(src, first, to, value)
		}
	}
	raw := src[from:to]
	blockScalar := len(raw) != 0 && (raw[0] == '|' || raw[0] == '>')
	if blockScalar {
		if text, ok := value.(string); ok && !strings.ContainsFunc(text, blockEscape) {
			return replaceBlockScalar(src, site, to, text)
		}
	}
	var prefix []byte
	if from == to && from > 0 && !bytes.ContainsAny(src[from-1:from], " \r\n\t") {
		prefix = []byte{' '}
	}
	out, err := encodeReplacement(prefix, value, quoteStyle(raw), site.tagged)
	if err != nil {
		return nil, err
	}
	if blockScalar {
		if len(site.line) != 0 {
			span := site.line[0]
			out = append(out, ' ')
			out = append(out, src[span.Start:span.End]...)
		}
		to = breakStart(src, to)
	}
	return core.Splice(src, from, to, out), nil
}

func encodeReplacement(dst []byte, value any, style byte, tagged bool) ([]byte, error) {
	if tagged {
		switch v := value.(type) {
		case string:
			return appendTaggedString(dst, v, style), nil
		case time.Time:
			return appendTimestamp(dst, v, style), nil
		}
	}
	return appendYAML(dst, value, style)
}

func replaceCollection(src []byte, first *core.Item, to int, value any) ([]byte, error) {
	from := siteOf(first).entry
	eol := localBreak(src, from)
	indent := blockIndentation(src, first)
	block, err := appendBlockYAML(nil, value, indent, eol)
	if err != nil {
		return nil, err
	}
	return core.Splice(src, from, to, block[len(eol)+len(indent):]), nil
}

func isNonemptyCollection(value any) bool {
	switch v := value.(type) {
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return false
}

func blockEscape(r rune) bool {
	return r != '\n' && needsEscape(r)
}

func replaceBlockScalar(src []byte, site streamSite, end int, text string) ([]byte, error) {
	headerEnd := lineEnd(src, site.token)
	body := afterLine(src, headerEnd)
	eol := localBreak(src, site.token)
	indent := src[body:body]
	for pos := body; pos < end; {
		stop := lineEnd(src, pos)
		line := src[pos:stop]
		if trimmed := bytes.TrimLeft(line, " "); len(trimmed) > 0 {
			indent = line[:len(line)-len(trimmed)]
			break
		}
		pos = afterLine(src, stop)
	}
	if len(indent) == 0 {
		indent = append(bytes.Repeat([]byte{' '}, site.entry-lineStart(src, site.entry)), ' ', ' ')
	}
	header := src[site.token:headerEnd]
	marker := header[0]
	if marker == '>' && strings.Contains(strings.TrimRight(text, "\n"), "\n") {
		marker = '|'
	}
	out := []byte{marker}
	suffix := bytes.TrimLeft(header[1:], "123456789-+")
	for _, b := range header[1 : len(header)-len(suffix)] {
		if b >= '1' && b <= '9' {
			out = append(out, b)
		}
	}
	switch {
	case !strings.HasSuffix(text, "\n"):
		out = append(out, '-')
	case strings.HasSuffix(text, "\n\n") || text == "\n" || bytes.Contains(header[:len(header)-len(suffix)], []byte("+")):
		out = append(out, '+')
	}
	out = append(out, suffix...)
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		out = append(out, eol...)
		if line != "" {
			out = append(out, indent...)
			out = append(out, line...)
		}
	}
	return core.Splice(src, site.token, breakStart(src, end), out), nil
}
