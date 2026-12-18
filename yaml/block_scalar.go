package yaml

import (
	"bytes"
	"strings"

	"github.com/dgavrilov/intact/internal/core"
)

func blockEscape(r rune) bool {
	return r != '\n' && needsEscape(r)
}

// replaceBlockScalar keeps the block style when it can hold the value.
// Otherwise the value becomes a flow scalar and keeps the header comment.
func replaceBlockScalar(src []byte, target *core.Item, end int, value any) ([]byte, error) {
	site := siteOf(target)
	headerEnd := lineEnd(src, site.token)
	header := readBlockHeader(src[site.token:headerEnd])
	to := breakStart(src, end)
	if text, ok := value.(string); ok {
		if out, ok := header.rewrite(src, target, headerEnd, end, text); ok {
			return core.Splice(src, site.token, to, out), nil
		}
	}
	out, err := encodeReplacement(nil, value, 0, site.tagged)
	if err != nil {
		return nil, err
	}
	return core.Splice(src, site.token, to, append(out, header.suffix...)), nil
}

// blockHeader holds the indicators of a block scalar header. The suffix holds
// the spaces and the comment after them.
type blockHeader struct {
	suffix               []byte
	marker, digit, chomp byte
	chompFirst           bool
}

func readBlockHeader(header []byte) blockHeader {
	h := blockHeader{marker: header[0]}
	for i := 1; i < len(header); i++ {
		switch b := header[i]; {
		case b >= '1' && b <= '9':
			h.digit, h.chompFirst = b, h.chomp != 0
		case b == '-' || b == '+':
			h.chomp = b
		default:
			h.suffix = header[i:]
			return h
		}
	}
	return h
}

// rewrite encodes text as the block scalar of h. It reports false when the
// block style cannot hold text.
func (h blockHeader) rewrite(src []byte, target *core.Item, headerEnd, end int, text string) ([]byte, bool) {
	hasBreak := breakStart(src, end) != end || afterLine(src, end) != end
	if strings.ContainsFunc(text, blockEscape) || !hasBreak && strings.HasSuffix(text, "\n") {
		return nil, false
	}
	site := siteOf(target)
	parent := site.entry - lineStart(src, site.entry)
	indent, ok := h.contentIndent(src, afterLine(src, headerEnd), end, target.Scalar, parent)
	if !ok {
		return nil, false
	}
	digit := h.digit
	if digit == 0 && leadingSpace(text) {
		step := indent - parent
		if step < 1 || step > 9 {
			return nil, false
		}
		digit = byte('0' + step)
	}
	out := make([]byte, 0, len(h.suffix)+len(text)+8)
	out = h.appendIndicators(append(out, h.marker), digit, chompOf(text, h.chomp))
	out = append(out, h.suffix...)
	return h.appendLines(out, text, indent, localBreak(src, site.token)), true
}

// contentIndent finds the indentation of the content. With an indentation
// indicator, the first content line can start with spaces of the value.
func (h blockHeader) contentIndent(src []byte, body, end int, old any, parent int) (int, bool) {
	for pos := body; pos < end; pos = afterLine(src, lineEnd(src, pos)) {
		line := src[pos:lineEnd(src, pos)]
		trimmed := bytes.TrimLeft(line, " ")
		if len(trimmed) == 0 {
			continue
		}
		spaces := len(line) - len(trimmed)
		if h.digit == 0 {
			return spaces, true
		}
		text, ok := old.(string)
		return spaces - firstIndent(text), ok
	}
	if h.digit != 0 {
		return parent + int(h.digit-'0'), true
	}
	return parent + 2, true
}

// firstIndent counts the leading spaces of the first line that has other characters.
func firstIndent(text string) int {
	for line := range strings.SplitSeq(text, "\n") {
		if trimmed := strings.TrimLeft(line, " "); trimmed != "" {
			return len(line) - len(trimmed)
		}
	}
	return 0
}

// leadingSpace reports whether automatic indentation detection would take
// leading spaces of text for indentation.
func leadingSpace(text string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, " ") {
			return true
		}
		if line != "" {
			return false
		}
	}
	return false
}

func chompOf(text string, old byte) byte {
	switch {
	case !strings.HasSuffix(text, "\n"):
		return '-'
	case strings.HasSuffix(text, "\n\n") || text == "\n" || old == '+':
		return '+'
	}
	return 0
}

func (h blockHeader) appendIndicators(out []byte, digit, chomp byte) []byte {
	if h.chompFirst && chomp != 0 {
		out = append(out, chomp)
		chomp = 0
	}
	if digit != 0 {
		out = append(out, digit)
	}
	if chomp != 0 {
		out = append(out, chomp)
	}
	return out
}

// appendLines writes the content lines. In a folded scalar, a single line
// break between two lines that do not start with a blank reads as a space,
// so such lines get one more empty line between them.
func (h blockHeader) appendLines(out []byte, text string, indent int, eol []byte) []byte {
	folds := false
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		out = append(out, eol...)
		if line == "" {
			continue
		}
		normal := line[0] != ' ' && line[0] != '\t'
		if h.marker == '>' && normal && folds {
			out = append(out, eol...)
		}
		folds = normal
		for range indent {
			out = append(out, ' ')
		}
		out = append(out, line...)
	}
	return out
}
