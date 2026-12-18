package yaml

import (
	"bytes"
	"slices"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

type backend struct{}

func (backend) Parse(src []byte) (*core.Item, error) { return readStream(src) }

func (backend) Comments(src []byte, root *core.Item, path []any, item *core.Item) (intact.Comments, error) {
	return streamComments(src, root, path, item)
}

func (backend) Apply(src []byte, root *core.Item, c core.Change) ([]byte, error) {
	if c.Op == core.OpComments {
		return patchComments(src, root, &c)
	}
	if err := checkTimes(c.Value); err != nil {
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
		return replaceValue(src, root, c.Target, c.Value)
	default:
		return editCollection(src, root, c)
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
	end, crossed := walkPath(root, path, true)
	site := siteOf(end)
	return !crossed && site.alias == nil && !site.pinned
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
	return appendBlockYAML(append(out, ':'), c.Value, []byte("  "), eol, defaultStep)
}

func quoteStyle(raw []byte) byte {
	if len(raw) != 0 && (raw[0] == '\'' || raw[0] == '"') {
		return raw[0]
	}
	return 0
}

func replaceValue(src []byte, root, target *core.Item, value any) ([]byte, error) {
	site := siteOf(target)
	if !site.flow && len(target.Children) > 0 {
		return replaceBlockCollection(src, root, target, value)
	}
	from, to := site.token, target.End
	if from == to && len(site.foot) != 0 && site.foot[0].Start < from {
		// An empty document value lies after the foot comment of the
		// document. The new value goes first to keep the comment a foot.
		from = lineStart(src, site.foot[0].Start)
		to = from
	}
	raw := src[from:to]
	if len(raw) != 0 && (raw[0] == '|' || raw[0] == '>') {
		return replaceBlockScalar(src, target, to, value)
	}
	var prefix []byte
	if from == to && from > 0 && !bytes.ContainsAny(src[from-1:from], " \r\n\t") {
		prefix = []byte{' '}
	}
	out, err := encodeReplacement(prefix, value, quoteStyle(raw), site.tagged)
	if err != nil {
		return nil, err
	}
	if from == to && to < len(src) && to == lineStart(src, to) {
		// An empty document value lies at the start of the next line, which
		// can hold a document marker.
		out = append(out, localBreak(src, to)...)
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

// replaceBlockCollection replaces the entries together with their comments.
// The comments of the collection itself stay.
func replaceBlockCollection(src []byte, root, target *core.Item, value any) ([]byte, error) {
	first, last := target.Children[0], target.Children[len(target.Children)-1]
	from, to := first.From, breakStart(src, last.To)
	if first.To <= first.From || last.To <= last.From {
		from, to = siteOf(first).entry, breakStart(src, target.End)
	}
	indent := blockIndentation(src, first)
	eol := localBreak(src, from)
	skip := len(eol) + len(indent)
	if from == lineStart(src, from) {
		skip = len(eol)
	}
	var out []byte
	var err error
	if isNonemptyCollection(value) {
		out, err = appendBlockYAML(nil, value, indent, eol, indentStep(src, root, target))
	} else {
		out = slices.Concat(eol, indent)
		out, err = encodeReplacement(out, value, 0, siteOf(target).tagged)
	}
	if err != nil {
		return nil, err
	}
	return core.Splice(src, from, to, out[skip:]), nil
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
