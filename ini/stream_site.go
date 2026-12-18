package ini

import "github.com/dgavrilov/intact/internal/core"

type layout struct {
	row
	head, foot       []row
	keyStart, keyEnd int
	comment          int
	last             int
}

func (l *layout) first() int {
	if len(l.head) > 0 {
		return l.head[0].start
	}
	return l.start
}

func (l *layout) limit() int {
	if len(l.foot) > 0 {
		return l.foot[len(l.foot)-1].next
	}
	return l.last
}

func layoutOf(x *core.Item) *layout { return x.Meta.(*layout) }

// The item and its source layout live for the same revision. Allocate them together.
type entry struct {
	item core.Item
	layout
}

const chunkSize = 64

// newEntry allocates entries in chunks.
func (s *stream) newEntry(r row, head []row) *entry {
	if len(s.entries) == 0 {
		s.entries = make([]entry, chunkSize)
	}
	e := &s.entries[0]
	s.entries = s.entries[1:]
	*e = entry{layout: layout{row: r, last: r.next, head: head, comment: -1}}
	e.item.Meta = &e.layout
	e.item.From, e.item.To = e.first(), r.next
	return e
}

func (s *stream) finishSection() {
	if s.section != s.root {
		s.section.To = layoutOf(s.section).limit()
	}
}

// A comment block directly after the last key of a container is its foot.
// A block after a blank line is detached and stays with no owner.
// A root without keys has no such position.
func (s *stream) closeBlock() {
	owner := s.section != s.root || len(s.root.Keys) > 0
	if owner && len(s.pending) > 0 && s.pending[0].start == layoutOf(s.section).last {
		layoutOf(s.section).foot = s.pending
	}
	s.pending = nil
}
