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

// A comment marker inside a bare value needs preceding whitespace. Paths ending
// in a backslash do not continue on the next line. Double a quote to escape it.
func (s *stream) parseValue(from int, e *entry) error {
	b := s.b
	start := skip(b, from, e.end)
	e.item.Kind = intact.String
	e.item.Start = start
	if start < e.end && (b[start] == '\'' || b[start] == '"') {
		return s.parseQuoted(start, e)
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
	return nil
}

func (s *stream) parseQuoted(start int, e *entry) error {
	b := s.b
	q := b[start]
	i := closingQuote(b, start, e.end)
	if i == e.end {
		return s.at(start, "unclosed quoted value")
	}
	if err := s.tailComment(i+1, &e.layout, "unexpected text after quote"); err != nil {
		return err
	}
	e.item.End = i + 1
	e.item.Scalar = strings.ReplaceAll(string(b[start+1:i]), string([]byte{q, q}), string(q))
	return nil
}

// closingQuote returns end if the quote at start does not close.
func closingQuote(b []byte, start, end int) int {
	q := b[start]
	for i := start + 1; i < end; i++ {
		if b[i] != q {
			continue
		}
		if i+1 < end && b[i+1] == q {
			i++
			continue
		}
		return i
	}
	return end
}

// Unlike bare values, quotes and section headers allow adjacent comments.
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
