package ini

import "bytes"

// Offsets refer to the unmodified UTF-8 revision. next includes the line break.
type row struct{ start, end, next int }

func space(b byte) bool  { return b == ' ' || b == '\t' }
func marker(b byte) bool { return b == ';' || b == '#' }

func skip(b []byte, i, end int) int {
	for i < end && space(b[i]) {
		i++
	}
	return i
}

func trim(b []byte, start, end int) int {
	for end > start && space(b[end-1]) {
		end--
	}
	return end
}

func nextRow(b []byte, pos int) row {
	r := row{start: pos, end: len(b), next: len(b)}
	if i := bytes.IndexByte(b[pos:], '\n'); i >= 0 {
		r.end = pos + i
		r.next = r.end + 1
		if r.end > pos && b[r.end-1] == '\r' {
			r.end--
		}
	}
	return r
}

func ending(src []byte, r row) string {
	if r.next > r.end {
		return string(src[r.end:r.next])
	}
	i := bytes.LastIndexByte(src[:r.start], '\n')
	if i < 0 {
		i = bytes.IndexByte(src, '\n')
	}
	if i > 0 && src[i-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}
