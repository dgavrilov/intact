package yaml

import (
	"bytes"
	"slices"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

func (backend) HasLineComment(_ []byte, n *core.Item) bool {
	site, ok := n.Meta.(*streamSite)
	return ok && len(site.line) != 0
}

// Core reparses the result and verifies comment ownership before commit.
func patchComments(src []byte, root *core.Item, c *core.Change) ([]byte, error) {
	item := c.Target
	old, err := streamComments(src, root, c.Path, item)
	if err != nil {
		return nil, err
	}
	site, want := siteOf(item), c.Comments
	if item.Start < 0 {
		return patchEmptyStream(src, site, want)
	}
	var out []byte
	cursor := 0
	if !slices.Equal(old.Head, want.Head) {
		at := lineStart(src, site.entry)
		indent := src[at:site.entry]
		if item == root || len(bytes.TrimSpace(indent)) != 0 {
			return nil, intact.ErrUnsupported
		}
		out, cursor = replaceBlock(src, out, cursor, at, indent, site.head, want.Head, false)
	}
	if c.ClearLine || old.Line != want.Line {
		out, cursor, err = patchLine(src, out, cursor, item, item == root, want.Line)
		if err != nil {
			return nil, err
		}
	}
	if !slices.Equal(old.Foot, want.Foot) {
		if site.flow || site.alias != nil || len(item.Children) == 0 {
			return nil, intact.ErrUnsupported
		}
		indent := blockIndentation(src, item.Children[0])
		at := afterLine(src, lineEnd(src, breakStart(src, item.End)))
		if len(site.foot) == 0 {
			at = skipDeeperComments(src, at, len(indent))
		}
		out, cursor = replaceBlock(src, out, cursor, at, indent, site.foot, want.Foot, true)
	}
	return append(out, src[cursor:]...), nil
}

func patchEmptyStream(src []byte, site streamSite, want intact.Comments) ([]byte, error) {
	if len(want.Head) != 0 || want.Line != "" {
		return nil, intact.ErrUnsupported
	}
	if len(src) == 0 {
		var out []byte
		for _, line := range want.Foot {
			out = append(appendComment(out, nil, line), '\n')
		}
		return out, nil
	}
	out, cursor := replaceBlock(src, nil, 0, len(src), nil, site.foot, want.Foot, true)
	return append(out, src[cursor:]...), nil
}

func patchLine(src, out []byte, cursor int, item *core.Item, root bool, text string) ([]byte, int, error) {
	at, end := inlineRange(src, item, siteOf(item), root)
	if at < cursor {
		return nil, 0, intact.ErrUnsupported
	}
	if text == "" {
		return append(out, bytes.TrimRight(src[cursor:at], " \t")...), end, nil
	}
	out = append(out, src[cursor:at]...)
	if at == end {
		out = append(out, ' ')
	}
	return appendComment(out, src[at:end], text), end, nil
}

func inlineRange(src []byte, item *core.Item, site streamSite, root bool) (int, int) {
	if len(site.line) != 0 {
		return site.line[0].Start, site.line[0].End
	}
	at := item.End
	switch {
	case len(item.Children) != 0 && !site.flow && site.alias == nil:
		at = lineEnd(src, site.entry)
		if root || at >= siteOf(item.Children[0]).entry {
			return -1, -1
		}
	case site.token < item.End && (src[site.token] == '|' || src[site.token] == '>'):
		at = lineEnd(src, site.token)
	case len(bytes.TrimSpace(src[at:lineEnd(src, at)])) != 0:
		return -1, -1
	}
	return at, at
}
