package jsonc

import (
	"bytes"
)

func lineStart(src []byte, pos int) int {
	return bytes.LastIndexByte(src[:pos], '\n') + 1
}

func indent(src []byte, pos int) []byte {
	line := src[lineStart(src, pos):pos]
	return line[:len(line)-len(bytes.TrimLeft(line, " \t"))]
}

func newline(src []byte, pos int) string {
	i := bytes.IndexByte(src[pos:], '\n')
	if i >= 0 {
		i += pos
	} else {
		i = bytes.LastIndexByte(src[:pos], '\n')
	}
	if i > 0 && src[i-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}

// indentUnit is the indentation of the first indented line: one tab or the
// spaces of one nesting level. A document without one uses two spaces.
func indentUnit(src []byte) []byte {
	for line := range bytes.Lines(src) {
		body := bytes.TrimLeft(line, " \t")
		if len(body) == len(line) || len(bytes.TrimSpace(body)) == 0 || body[0] == '*' {
			continue
		}
		ws := line[:len(line)-len(body)]
		if ws[0] == '\t' {
			return []byte{'\t'}
		}
		return ws[:len(ws)-len(bytes.TrimLeft(ws, " "))]
	}
	return []byte("  ")
}

// Eat indentation and a line ending only if the removed range occupied the
// entire line. Otherwise the line may still hold a sibling or a delimiter.
func wholeLine(src []byte, start, end int) (int, int) {
	left := lineStart(src, start)
	if len(bytes.TrimSpace(src[left:start])) != 0 {
		return start, end
	}
	right := end + len(src[end:]) - len(bytes.TrimLeft(src[end:], " \t\r"))
	if right < len(src) && src[right] == '\n' {
		return left, right + 1
	}
	return start, end
}
