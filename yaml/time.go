package yaml

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"gitlab.com/phpboyscout/go/yamldoc"

	"github.com/dgavrilov/intact"
)

// yamldoc reads every timestamp in UTC and writes a new one in UTC. Keep the
// offset of the source text when reading, and write the offset of the value.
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

// localTime gives a timestamp value the offset of its source text.
func localTime(n yamldoc.Node, v any) (any, error) {
	t, ok := v.(time.Time)
	if !ok {
		return v, nil
	}
	text, err := n.LiteralText()
	if err != nil {
		return nil, wrap("timestamp text", err)
	}
	offset, ok := offsetOf(text)
	if !ok {
		return nil, fmt.Errorf("timestamp %q", text)
	}
	if offset == 0 {
		return t, nil
	}
	return t.In(time.FixedZone("", offset)), nil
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

type patch struct {
	start, end int
	text       string
}

// setOffsets writes the requested offsets into the timestamps of the value at path.
func setOffsets(out []byte, path []any, want map[instant]stamp) ([]byte, error) {
	file, err := yamldoc.Parse(out, yamldoc.Options{})
	if err != nil {
		return nil, fmt.Errorf("%w: YAML timestamp: %w", intact.ErrUnsupported, err)
	}
	n, err := selectNode(file.Snapshot(), path)
	if err != nil {
		return nil, fmt.Errorf("%w: YAML timestamp: %w", intact.ErrUnsupported, err)
	}
	var patches []patch
	if err := timePatches(n, want, &patches); err != nil {
		return nil, fmt.Errorf("%w: YAML timestamp: %w", intact.ErrUnsupported, err)
	}
	var b bytes.Buffer
	cursor := 0
	for _, p := range patches {
		b.Write(out[cursor:p.start])
		b.WriteString(p.text)
		cursor = p.end
	}
	b.Write(out[cursor:])
	return b.Bytes(), nil
}

// timePatches adds a patch for each timestamp under n, in source order.
func timePatches(n yamldoc.Node, want map[instant]stamp, patches *[]patch) error {
	s, err := n.Syntax()
	if err != nil {
		return wrap("syntax", err)
	}
	var children []yamldoc.Node
	switch s.Kind {
	case yamldoc.KindScalar:
		return timePatch(n, s, want, patches)
	case yamldoc.KindSequence:
		children, err = n.Items()
	case yamldoc.KindMapping:
		var entries []yamldoc.Entry
		entries, err = n.Entries()
		for _, e := range entries {
			children = append(children, e.Value)
		}
	}
	if err != nil {
		return wrap("children", err)
	}
	for _, child := range children {
		if err := timePatches(child, want, patches); err != nil {
			return err
		}
	}
	return nil
}

func timePatch(n yamldoc.Node, s yamldoc.SyntaxInfo, want map[instant]stamp, patches *[]patch) error {
	v, err := n.Value()
	if err != nil {
		return wrap("value", err)
	}
	t, ok := v.(time.Time)
	if !ok {
		return nil
	}
	w, ok := want[instant{t.Unix(), t.Nanosecond()}]
	if !ok {
		return nil
	}
	text, err := n.LiteralText()
	if err != nil {
		return wrap("timestamp text", err)
	}
	if offset, _ := offsetOf(text); offset == w.offset {
		return nil
	}
	raw, err := n.Raw()
	if err != nil {
		return wrap("raw", err)
	}
	end := s.Location.Span.End
	if s.Style == yamldoc.StyleSingleQuoted || s.Style == yamldoc.StyleDoubleQuoted {
		raw, end = raw[:len(raw)-1], end-1
	}
	if s.Style == yamldoc.StyleLiteral || s.Style == yamldoc.StyleFolded || !bytes.HasSuffix(raw, []byte(text)) {
		return fmt.Errorf("timestamp %q has escapes or a block style", text)
	}
	*patches = append(*patches, patch{end - len(text), end, w.text})
	return nil
}
