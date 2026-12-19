package yaml_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/yaml"
)

func parse(t *testing.T, src string) *yaml.Document {
	t.Helper()
	d, err := yaml.Parse([]byte(src))
	must(t, err)
	return d
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func exact(t *testing.T, d *yaml.Document, want string) {
	t.Helper()
	got, err := d.Bytes()
	must(t, err)
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// The scanner reads through a buffer that moves its unread text to the start.
// A U+FEFF at the start of the buffer must not affect later lines.
func TestByteOrderMarkInText(t *testing.T) {
	t.Parallel()
	const bom = "\uFEFF"
	var keys strings.Builder
	for i := range 50 {
		fmt.Fprintf(&keys, "key%d: v%d\n", i, i)
	}
	comment := "# " + strings.Repeat(bom, 700) + "\n"
	for _, tc := range []struct {
		name, src, key, want string
	}{
		{"comment", comment + keys.String(), "key49", "v49"},
		{"anchor after comment", comment + "a: &x one\nb: *x\n", "b", "one"},
		{"line start", "pad: " + strings.Repeat("x", 600) + "\n" + bom + "key0: v0\n", bom + "key0", "v0"},
		{"stream start", bom + bom + "a: one\n", "a", "one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := parse(t, tc.src).At(tc.key).AsString()
			must(t, err)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLiteralPathsAndStream(t *testing.T) {
	t.Parallel()
	const rest = "...\r\n# separator\n---\r\n'a.b': [second] # untouched"
	d := parse(t, "---\n'a.b': ['first', 0x10]  # list\r\na: {b: true}\n"+rest)
	list := d.At("a.b")
	raw, err := list.At(1).Raw()
	must(t, err)
	if string(raw) != "0x10" {
		t.Fatal(string(raw))
	}
	must(t, list.At(1).Set(16))
	if d.Modified() {
		t.Fatal("equivalent integer changed spelling")
	}
	must(t, list.At(0).Set("new"))
	must(t, list.Insert(1, false))
	must(t, list.At(2).Delete())
	must(t, list.Append(nil))
	must(t, list.Rename("a/b*"))
	exact(t, d, "---\n'a/b*': ['new', false, null]  # list\r\na: {b: true}\n"+rest)
	if d.At("a/b*", 2).Kind() != intact.Null || d.At("a", "b").Kind() != intact.Bool {
		t.Fatal("edited the wrong path or lost the null")
	}
}

func TestBlockEdits(t *testing.T) {
	t.Parallel()
	d := parse(t, "config:\r\n  # attached\r\n  x: old  # remove\r\n  # tail\r\nother: |-\n  keep # text")
	must(t, d.At("config", "x").Delete())
	exact(t, d, "config:\r\n  {}\r\n  # tail\r\nother: |-\n  keep # text")
	must(t, d.At("config", "[0]").Set([]any{"true", 3}))
	got, err := d.At("config", "[0]", 0).AsString()
	must(t, err)
	if got != "true" {
		t.Fatalf("got %q, want string true", got)
	}
	got, err = d.At("other").AsString()
	must(t, err)
	if got != "keep # text" {
		t.Fatalf("block scalar was changed to %q", got)
	}
}

func TestAnchorAndAlias(t *testing.T) {
	t.Parallel()
	const src = "base: &defaults\r\n  port: 80\ncopy: *defaults  # ref\r\nother: 1"
	d := parse(t, src)
	raw, err := d.At("copy").Raw()
	must(t, err)
	if string(raw) != "*defaults" {
		t.Fatalf("alias raw = %q", raw)
	}
	for _, op := range []func() error{
		func() error { return d.At("copy", "port").Set(443) },
		func() error { return d.At("copy", "port").Rename("secret") },
		func() error { return d.At("copy", "port").SetLineComment("wrong owner") },
		func() error { return d.At("copy").Set(1) },
		func() error { return d.At("base").Delete() },
		func() error { return d.At("base", "port").Set(443) },
	} {
		if err = op(); !errors.Is(err, intact.ErrUnsupported) {
			t.Fatalf("unsafe alias edit returned %v", err)
		}
		exact(t, d, src)
	}
	must(t, d.At("copy").Delete())
	exact(t, d, "base: &defaults\r\n  port: 80\nother: 1")
	must(t, d.At("base", "port").Set(443))
	exact(t, d, "base: &defaults\r\n  port: 443\nother: 1")
}

func TestCommentOwnership(t *testing.T) {
	t.Parallel()
	const src = "# detached\n\napp:\r\n  #  field\r\n  value: 'a # b'   #  old\n  # tail\r\nnext: true"
	d := parse(t, src)
	field := d.At("app", "value")
	c, err := field.Comments()
	must(t, err)
	if !slices.Equal(c.Head, []string{"field"}) || c.Line != "old" || len(c.Foot) != 0 {
		t.Fatal(c)
	}
	c, err = d.At("app").Comments()
	must(t, err)
	if len(c.Head) != 0 || !slices.Equal(c.Foot, []string{"tail"}) {
		t.Fatal(c)
	}
	must(t, field.SetHeadComment("renamed"))
	must(t, field.SetLineComment("changed"))
	must(t, d.At("app").SetFootComment("end"))
	exact(t, d, "# detached\n\napp:\r\n  #  renamed\r\n  value: 'a # b'   #  changed\n  # end\r\nnext: true")
	must(t, field.SetComments(intact.Comments{}))
	must(t, d.At("app").SetFootComment())
	exact(t, d, "# detached\n\napp:\r\n  value: 'a # b'\nnext: true")
}

func TestAddComments(t *testing.T) {
	t.Parallel()
	d := parse(t, "list:\r\n  - one\r\n  - two")
	item := d.At("list", 1)
	must(t, item.SetHeadComment("first", "second"))
	must(t, item.SetLineComment("note"))
	must(t, d.At("list").SetFootComment("end"))
	exact(t, d, "list:\r\n  - one\r\n  # first\r\n  # second\r\n  - two # note\r\n  # end")
	must(t, item.Delete())
	exact(t, d, "list:\r\n  - one\r\n  # end")
}

func TestTaggedValueAndLiteralKeys(t *testing.T) {
	t.Parallel()
	d := parse(t, "'0': !!str 123\nitems:\n  - value # keep\n")
	if err := d.At("0").Set(123); !errors.Is(err, intact.ErrUnsupported) {
		t.Fatal(err)
	}
	must(t, d.At("0").Set("456"))
	must(t, d.At("items", 0).Set("true"))
	exact(t, d, "'0': !!str 456\nitems:\n  - \"true\" # keep\n")
	must(t, d.At("a.b[*]").Set(nil))
	if d.At("a.b[*]").Kind() != intact.Null || d.At("a").Exists() {
		t.Fatal("literal null key was expanded")
	}
}

func TestEmptyStream(t *testing.T) {
	t.Parallel()
	d := parse(t, "# stream\r\n")
	must(t, d.At("items").Set([]any{1, 2}))
	exact(t, d, "# stream\r\n---\r\nitems:\r\n  - 1\r\n  - 2\r\n")
}

func TestUnsupportedPlacementRollsBack(t *testing.T) {
	t.Parallel()
	const src = "list: [one, two]\nx: 1"
	d := parse(t, src)
	err := d.Edit(func(root yaml.Node) error {
		if err := root.At("x").Set(2); err != nil {
			return err
		}
		return root.At("list", 0).SetLineComment("would hide the next value")
	})
	if !errors.Is(err, intact.ErrUnsupported) {
		t.Fatal(err)
	}
	exact(t, d, src)
}

func TestInvalidOrUnrepresentable(t *testing.T) {
	t.Parallel()
	for name, src := range map[string]string{
		"syntax":       "a: [unclosed",
		"nul":          "a\x00:\x00 \x001\x00",
		"duplicate":    "a: 1\n'a': 2",
		"complex key":  "? [a, b]\n: value",
		"nonstring":    "123: value",
		"alias cycle":  "key: &a [*a]",
		"unbound":      "copy: *missing",
		"custom tag":   "v: !secret passthrough",
		"out of range": "key: 9223372036854775808",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := yaml.Parse([]byte(src)); !errors.Is(err, intact.ErrSyntax) && !errors.Is(err, intact.ErrUnsupported) {
				t.Fatalf("got %v for %q", err, src)
			}
		})
	}
}

func TestEditKeepsNeighbours(t *testing.T) {
	t.Parallel()
	const src = "# a head\na: 1 # a line\n# b head\nb:\n  - x # x line\n  # y head\n  - y\n  # b foot\n" +
		"c: {k: v, l: w} # c line\n"
	want := map[string]intact.Comments{
		"a": {Head: []string{"a head"}, Line: "a line"},
		"b": {Head: []string{"b head"}, Foot: []string{"b foot"}},
		"c": {Line: "c line"},
	}
	raw := map[string]string{"a": "1", "b": "- x # x line\n  # y head\n  - y", "c": "{k: v, l: w}"}
	for name, edit := range map[string]struct {
		run    func(*yaml.Document) error
		target string
	}{
		"set":         {func(d *yaml.Document) error { return d.At("a").Set(2) }, "a"},
		"delete":      {func(d *yaml.Document) error { return d.At("a").Delete() }, "a"},
		"set map":     {func(d *yaml.Document) error { return d.At("c").Set(map[string]any{"m": 1}) }, "c"},
		"delete item": {func(d *yaml.Document) error { return d.At("b", 0).Delete() }, "b"},
		"insert item": {func(d *yaml.Document) error { return d.At("b").Insert(1, "z") }, "b"},
		"append":      {func(d *yaml.Document) error { return d.At("b").Append("z") }, "b"},
		"flow key":    {func(d *yaml.Document) error { return d.At("c", "k").Delete() }, "c"},
		"new key":     {func(d *yaml.Document) error { return d.At("d").Set(4) }, ""},
		"rename":      {func(d *yaml.Document) error { return d.At("a").Rename("z") }, "a"},
		"comment":     {func(d *yaml.Document) error { return d.At("b", 1).SetLineComment("y line") }, "b"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := parse(t, src)
			must(t, edit.run(d))
			for key, comments := range want {
				if key == edit.target {
					continue
				}
				got, err := d.At(key).Comments()
				must(t, err)
				if got.Line != comments.Line || !slices.Equal(got.Head, comments.Head) ||
					!slices.Equal(got.Foot, comments.Foot) {
					t.Fatalf("%s: got %+v, want %+v", key, got, comments)
				}
				r, err := d.At(key).Raw()
				must(t, err)
				if string(r) != raw[key] {
					t.Fatalf("%s: got %q, want %q", key, r, raw[key])
				}
			}
		})
	}
}
