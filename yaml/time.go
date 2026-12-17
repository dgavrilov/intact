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

type stamp struct {
	text   string
	offset int
}

// wantTimes collects the text of each timestamp in v by its instant.
// YAML cannot write an offset with seconds. One instant can have one offset only.
func wantTimes(v any) (map[instant]stamp, error) {
	var want map[instant]stamp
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
			if want == nil {
				want = make(map[instant]stamp)
			}
			return addTime(want, x)
		}
		return nil
	}
	// Go does not fix the order of reading want and calling walk in one return.
	err := walk(v)
	return want, err
}

func addTime(want map[instant]stamp, t time.Time) error {
	_, offset := t.Zone()
	text := t.Format(time.RFC3339Nano)
	if got, ok := offsetOf(text); !ok || got != offset {
		return fmt.Errorf("%w: YAML timestamp %s", intact.ErrUnsupported, text)
	}
	key := instant{t.Unix(), t.Nanosecond()}
	if old, ok := want[key]; ok && old.offset != offset {
		return fmt.Errorf("%w: one instant with two offsets", intact.ErrUnsupported)
	}
	want[key] = stamp{text, offset}
	return nil
}
