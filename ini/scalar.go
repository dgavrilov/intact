package ini

import (
	"strings"

	"github.com/dgavrilov/intact"
)

func validKey(key string, section bool) bool {
	if key == "" || strings.Trim(key, " \t") != key || strings.ContainsAny(key, "\x00\r\n") {
		return false
	}
	if section {
		return !strings.ContainsAny(key, "[]")
	}
	return !marker(key[0]) && key[0] != '[' && !strings.ContainsAny(key, "=:")
}

// A comment marker inside a value needs preceding whitespace. Paths ending in
// a backslash do not continue on the next line. A value in matching quotes
// loses the outer pair only; the text inside is literal.
func (s *stream) parseValue(from int, e *entry) {
	b := s.b
	start := skip(b, from, e.end)
	e.item.Kind = intact.String
	e.item.Start = start
	if start < e.end && (b[start] == '\'' || b[start] == '"') {
		if i := closingQuote(b, start, e.end); i >= 0 {
			e.item.End = i + 1
			e.item.Scalar = string(b[start+1 : i])
			if tail := skip(b, i+1, e.end); tail < e.end {
				e.comment = tail
			}
			return
		}
	}
	end := e.end
	for i := start; i < end; i++ {
		if marker(b[i]) && i > from && space(b[i-1]) {
			e.comment = i
			end = i
			break
		}
	}
	end = trim(b, start, end)
	e.item.End = end
	e.item.Scalar = string(b[start:end])
}

// closingQuote returns the first quote that matches the one at start and is
// followed only by blanks, or by blanks and a comment. It returns -1 if there
// is none; the value is then bare.
func closingQuote(b []byte, start, end int) int {
	q := b[start]
	for i := start + 1; i < end; i++ {
		if b[i] != q {
			continue
		}
		if tail := skip(b, i+1, end); tail == end || tail > i+1 && marker(b[tail]) {
			return i
		}
	}
	return -1
}

// Unlike values, section headers allow adjacent comments.
func (s *stream) tailComment(from int, l *layout, message string) error {
	tail := skip(s.b, from, l.end)
	if tail == l.end {
		return nil
	}
	if !marker(s.b[tail]) {
		return s.at(tail, message)
	}
	l.comment = tail
	return nil
}
