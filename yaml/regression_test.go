package yaml_test

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/yaml"
)

func unsupported(t *testing.T, d *yaml.Document, src string, err error) {
	t.Helper()
	if !errors.Is(err, intact.ErrUnsupported) {
		t.Fatalf("got %v, want ErrUnsupported", err)
	}
	exact(t, d, src)
}

func TestReferencedAnchorIsReadOnly(t *testing.T) {
	t.Parallel()
	const src = "c: &anc\n  d: 1\ne: *anc\nl: &s [1]\nr: *s\n&k a: 1\nb: *k\n"
	for name, edit := range map[string]func(*yaml.Document) error{
		"set inside":    func(d *yaml.Document) error { return d.At("c", "d").Set(42) },
		"set anchored":  func(d *yaml.Document) error { return d.At("c").Set(1) },
		"delete inside": func(d *yaml.Document) error { return d.At("c", "d").Delete() },
		"delete":        func(d *yaml.Document) error { return d.At("c").Delete() },
		"rename inside": func(d *yaml.Document) error { return d.At("c", "d").Rename("x") },
		"add key":       func(d *yaml.Document) error { return d.At("c", "new").Set(1) },
		"append":        func(d *yaml.Document) error { return d.At("l").Append(2) },
		"insert":        func(d *yaml.Document) error { return d.At("l").Insert(0, 0) },
		"set item":      func(d *yaml.Document) error { return d.At("l", 0).Set(2) },
		"rename key":    func(d *yaml.Document) error { return d.At("a").Rename("z") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := parse(t, src)
			unsupported(t, d, src, edit(d))
		})
	}
	d := parse(t, src)
	must(t, d.At("c", "d").SetLineComment("x"))
	must(t, d.At("c").Rename("x"))
	must(t, d.At("a").Set(2))
	exact(t, d, "x: &anc\n  d: 1 # x\ne: *anc\nl: &s [1]\nr: *s\n&k a: 2\nb: *k\n")
}

func TestUnreferencedAnchorIsEditable(t *testing.T) {
	t.Parallel()
	d := parse(t, "c: &anc\n  d: 1\n")
	must(t, d.At("c", "d").Set(42))
	exact(t, d, "c: &anc\n  d: 42\n")
}

func TestTimestampKeepsOffset(t *testing.T) {
	t.Parallel()
	zone := time.FixedZone("", 3*3600+30*60)
	when := time.Date(2020, 1, 2, 13, 34, 5, 123, zone)
	d := parse(t, "a: 1\nlist: [x]\n")
	must(t, d.At("a").Set(when))
	must(t, d.At("b").Set(map[string]any{"t": when.In(time.UTC)}))
	must(t, d.At("list").Append(when.In(time.FixedZone("", -5*3600))))
	exact(t, d, "a: !<tag:yaml.org,2002:timestamp> 2020-01-02T13:34:05.000000123+03:30\nlist: [x, "+
		"!<tag:yaml.org,2002:timestamp> 2020-01-02T05:04:05.000000123-05:00]\n"+
		"b:\n  t: !<tag:yaml.org,2002:timestamp> 2020-01-02T10:04:05.000000123Z\n")
	for _, tc := range []struct {
		node   yaml.Node
		offset int
	}{
		{d.At("a"), 3*3600 + 30*60},
		{d.At("b", "t"), 0},
		{d.At("list", 1), -5 * 3600},
	} {
		v, err := tc.node.Value()
		must(t, err)
		got, ok := v.(time.Time)
		if _, off := got.Zone(); !ok || !got.Equal(when) || off != tc.offset {
			t.Fatalf("got %#v, want offset %d", v, tc.offset)
		}
	}
}

func TestTimestampOffsetRead(t *testing.T) {
	t.Parallel()
	d := parse(t, "a: !!timestamp 2020-01-02 10:04:05.5 +3\nb: !!timestamp 2020-01-02\n")
	v, err := d.At("a").Value()
	must(t, err)
	got, ok := v.(time.Time)
	if _, off := got.Zone(); !ok || off != 3*3600 || got.Hour() != 10 {
		t.Fatalf("got %#v", v)
	}
	v, err = d.At("b").Value()
	must(t, err)
	if got, ok := v.(time.Time); !ok || got.Location() != time.UTC {
		t.Fatalf("got %#v", v)
	}
	d = parse(t, "a: !!timestamp '2020-01-02T10:04:05-03:00' # c\n")
	must(t, d.At("a").Set(time.Date(2020, 1, 2, 14, 4, 5, 0, time.FixedZone("", 3600))))
	exact(t, d, "a: !!timestamp '2020-01-02T14:04:05+01:00' # c\n")
}

func TestTimestampWithoutMinuteOffset(t *testing.T) {
	t.Parallel()
	const src = "a: 1\n"
	d := parse(t, src)
	when := time.Date(2020, 1, 2, 3, 4, 5, 0, time.FixedZone("LMT", 2*3600+30*60+17))
	unsupported(t, d, src, d.At("a").Set(when))
	unsupported(t, d, src, d.At("b").Set([]any{when}))
}

func TestAliasKey(t *testing.T) {
	t.Parallel()
	const src = "k: &n name\nm:\n  *n : v # c\n  o: 1\n"
	d := parse(t, src)
	members := maps.Collect(func(yield func(string, string) bool) {
		for key, node := range d.At("m").Members() {
			s, _ := node.Raw()
			if !yield(key, string(s)) {
				return
			}
		}
	})
	if !maps.Equal(members, map[string]string{"name": "v", "o": "1"}) {
		t.Fatal(members)
	}
	c, err := d.At("m", "name").Comments()
	must(t, err)
	if c.Line != "c" || len(c.Head)+len(c.Foot) != 0 {
		t.Fatal(c)
	}
	unsupported(t, d, src, d.At("m", "name").Rename("x"))
	unsupported(t, d, src, d.At("k").Set("other"))
	must(t, d.At("m", "name").Set("w"))
	must(t, d.At("m", "o").Rename("p"))
	exact(t, d, "k: &n name\nm:\n  *n : w # c\n  p: 1\n")
	must(t, d.At("m", "name").Delete())
	exact(t, d, "k: &n name\nm:\n  p: 1\n")
	if _, err := yaml.Parse([]byte("k: &n name\nm:\n  name: 1\n  *n : v\n")); !errors.Is(err, intact.ErrSyntax) {
		t.Fatalf("duplicate alias key returned %v", err)
	}
	if _, err := yaml.Parse([]byte("k: &n [1]\nm:\n  *n : v\n")); !errors.Is(err, intact.ErrUnsupported) &&
		!errors.Is(err, intact.ErrSyntax) {
		t.Fatalf("sequence alias key returned %v", err)
	}
}

func TestCommentsOnlyStream(t *testing.T) {
	t.Parallel()
	d := parse(t, "# c\n")
	c, err := d.At().Comments()
	must(t, err)
	if !slices.Equal(c.Foot, []string{"c"}) || len(c.Head) != 0 || c.Line != "" {
		t.Fatal(c)
	}
	must(t, d.At().SetFootComment("x", "y"))
	exact(t, d, "# x\n# y\n")
	c, err = d.At().Comments()
	must(t, err)
	if !slices.Equal(c.Foot, []string{"x", "y"}) {
		t.Fatal(c)
	}
	unsupported(t, d, "# x\n# y\n", d.At().SetHeadComment("h"))
	unsupported(t, d, "# x\n# y\n", d.At().SetLineComment("l"))
	must(t, d.At().SetFootComment())
	exact(t, d, "")
	must(t, d.At().SetFootComment("new"))
	exact(t, d, "# new\n")

	d = parse(t, "# detached\r\n\r\n  #  old\r\n")
	must(t, d.At().SetFootComment("new"))
	exact(t, d, "# detached\r\n\r\n  #  new\r\n")
	must(t, d.At("k").Set(1))
	exact(t, d, "# detached\r\n\r\n  #  new\r\n---\r\nk: 1\r\n")
}
