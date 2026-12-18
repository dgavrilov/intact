package toml

import (
	"bytes"
)

func (s source) line(i int) int { return bytes.LastIndexByte(s[:i], '\n') + 1 }

func (s source) after(i int) int {
	if j := bytes.IndexByte(s[i:], '\n'); j >= 0 {
		return i + j + 1
	}
	return len(s)
}

func (s source) lineEnd(i int) int {
	end := s.after(i)
	for end > i && (s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return end
}

// trimBlank removes leading and trailing spaces and tabs.
func trimBlank(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t') {
		b = b[:len(b)-1]
	}
	return b
}

func (s source) spaces(i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func (s source) trivia(i int) int {
	for i < len(s) {
		switch s[i] {
		case '#':
			i = s.after(i)
		case ' ', '\t', '\r', '\n':
			i++
		default:
			return i
		}
	}
	return i
}

func (s source) newline(pos int) string {
	end := s.after(pos)
	if end == 0 || s[end-1] != '\n' {
		end = s.line(pos)
	}
	if end >= 2 && s[end-2] == '\r' {
		return "\r\n"
	}
	return "\n"
}

func (s source) addLines(at int, text []byte, nl string) patch {
	if at > 0 && s[at-1] != '\n' {
		text = append([]byte(nl), text...)
	} else if len(s) > 0 {
		text = append(text, nl...)
	}
	return patch{span{at, at}, text}
}
