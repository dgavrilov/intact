package yaml

import (
	"bytes"

	"github.com/dgavrilov/intact/yaml/internal/parser"
)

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
	src, out []byte, cursor, at int, indent []byte, old []parser.Span, lines []string, tail bool,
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
