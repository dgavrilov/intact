package yaml

import (
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/dgavrilov/intact"
)

var timestampPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{1,2}-[0-9]{1,2}` +
	`(?:(?:[Tt]|[ \t]+)[0-9]{1,2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]*)?` +
	`(?:[ \t]*(?:Z|([-+])([0-9]{1,2})(?::([0-9]{2}))?))?)?$`)

// offsetOf returns the UTC offset in seconds of the timestamp text.
func offsetOf(text string) (int, bool) {
	m := timestampPattern.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	if m[1] == "" {
		return 0, true
	}
	// The pattern admits only digits. Missing minutes are an empty group and read as 0.
	hours, _ := strconv.Atoi(m[2])
	minutes, _ := strconv.Atoi(m[3])
	offset := (hours*60 + minutes) * 60
	if m[1] == "-" {
		offset = -offset
	}
	return offset, true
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
