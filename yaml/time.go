package yaml

import (
	"fmt"
	"time"

	"github.com/dgavrilov/intact"
)

// timestamp holds the parts of a timestamp in the YAML timestamp syntax.
// The clock includes the fraction. The sign is 0 without a numeric offset.
type timestamp struct {
	date, clock    string
	sign           byte
	hours, minutes int
}

func (t timestamp) offset() int {
	offset := (t.hours*60 + t.minutes) * 60
	if t.sign == '-' {
		return -offset
	}
	return offset
}

// scanTimestamp matches the YAML 1.1 timestamp syntax:
//
//	[0-9]{4}-[0-9]{1,2}-[0-9]{1,2}
//	(([Tt]|[ \t]+)[0-9]{1,2}:[0-9]{2}:[0-9]{2}(\.[0-9]*)?
//	([ \t]*(Z|[-+][0-9]{1,2}(:[0-9]{2})?))?)?
func scanTimestamp(s string) (timestamp, bool) {
	var t timestamp
	c := cursor{s: s}
	if !c.digits(4, 4) || !c.skip('-') || !c.digits(1, 2) || !c.skip('-') || !c.digits(1, 2) {
		return t, false
	}
	t.date = s[:c.pos]
	if c.pos == len(s) {
		return t, true
	}
	if !c.skip('T') && !c.skip('t') && c.blanks() == 0 {
		return t, false
	}
	start := c.pos
	if !c.digits(1, 2) || !c.skip(':') || !c.digits(2, 2) || !c.skip(':') || !c.digits(2, 2) {
		return t, false
	}
	if c.skip('.') {
		c.digits(0, len(s))
	}
	t.clock = s[start:c.pos]
	end := c.pos
	c.blanks()
	switch {
	case c.skip('Z'):
	case c.skip('+'), c.skip('-'):
		t.sign = s[c.pos-1]
		at := c.pos
		if !c.digits(1, 2) {
			return t, false
		}
		t.hours = number(s[at:c.pos])
		if c.skip(':') {
			at = c.pos
			if !c.digits(2, 2) {
				return t, false
			}
			t.minutes = number(s[at:c.pos])
		}
	default:
		return t, end == len(s)
	}
	return t, c.pos == len(s)
}

type cursor struct {
	s   string
	pos int
}

func (c *cursor) skip(b byte) bool {
	if c.pos < len(c.s) && c.s[c.pos] == b {
		c.pos++
		return true
	}
	return false
}

func (c *cursor) blanks() int {
	n := countPrefix(c.s[c.pos:], func(b byte) bool { return b == ' ' || b == '\t' })
	c.pos += n
	return n
}

// digits consumes up to most digits and reports whether there were at least fewest.
func (c *cursor) digits(fewest, most int) bool {
	n := min(countPrefix(c.s[c.pos:], isDecimal), most)
	c.pos += n
	return n >= fewest
}

// number converts at most two decimal digits.
func number(s string) int {
	n := 0
	for i := range len(s) {
		n = n*10 + int(s[i]-'0')
	}
	return n
}

// offsetOf returns the UTC offset in seconds of the timestamp text.
func offsetOf(text string) (int, bool) {
	t, ok := scanTimestamp(text)
	return t.offset(), ok
}

type instant struct {
	seconds int64
	nanos   int
}

// checkTimes rejects timestamps in v that YAML cannot write. YAML cannot
// write an offset with seconds, and one instant can have one offset only.
func checkTimes(v any) error {
	var offsets map[instant]int
	var walk func(any) error
	walk = func(v any) error {
		switch x := v.(type) {
		case map[string]any:
			for _, child := range x {
				if err := walk(child); err != nil {
					return err
				}
			}
		case []any:
			for _, child := range x {
				if err := walk(child); err != nil {
					return err
				}
			}
		case time.Time:
			if offsets == nil {
				offsets = make(map[instant]int)
			}
			return addTime(offsets, x)
		}
		return nil
	}
	return walk(v)
}

func addTime(offsets map[instant]int, t time.Time) error {
	_, offset := t.Zone()
	if got, ok := offsetOf(t.Format(time.RFC3339Nano)); !ok || got != offset {
		return fmt.Errorf("%w: YAML timestamp %s", intact.ErrUnsupported, t.Format(time.RFC3339Nano))
	}
	key := instant{t.Unix(), t.Nanosecond()}
	if old, ok := offsets[key]; ok && old != offset {
		return fmt.Errorf("%w: one instant with two offsets", intact.ErrUnsupported)
	}
	offsets[key] = offset
	return nil
}
