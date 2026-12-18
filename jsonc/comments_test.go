package jsonc_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc"
)

func TestAddComments(t *testing.T) {
	d := parse(t, "{\r\n  \"a\": 1,\r\n  \"b\": 2\r\n}")
	a := d.At("a")
	want := intact.Comments{Head: []string{"a", "b"}, Line: "kept"}
	check(t, d, a.SetComments(want), "{\r\n  // a\r\n  // b\r\n  \"a\": 1, // kept\r\n  \"b\": 2\r\n}")
	if got, err := a.Comments(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	check(t, d, a.SetComments(intact.Comments{}), "{\r\n  \"a\": 1,\r\n  \"b\": 2\r\n}")
	check(t, d, d.At().SetFootComment("end"), "{\r\n  \"a\": 1,\r\n  \"b\": 2\r\n}\r\n// end")
	if got, err := d.At().Comments(); err != nil || !reflect.DeepEqual(got.Foot, []string{"end"}) {
		t.Fatal(got, err)
	}
	check(t, d, d.At("c").Set([]float64{1, 2.5}), "{\r\n  \"a\": 1,\r\n  \"b\": 2,\r\n  \"c\": [\r\n    1.0,\r\n    2.5\r\n  ]\r\n}\r\n// end")
}

func TestTrailingCommentWithoutNewline(t *testing.T) {
	d := parse(t, `{"x":1} // keep`)
	check(t, d, d.At("x").Set(2), `{"x":2} // keep`)
	check(t, d, d.At().SetLineComment("changed"), `{"x":2} // changed`)
}

func wantLine(t *testing.T, n jsonc.Node, want string) {
	t.Helper()
	c, err := n.Comments()
	if err != nil || c.Line != want {
		t.Fatalf("line comment %q (%v), want %q", c.Line, err, want)
	}
}

func TestCommentOwnership(t *testing.T) {
	d := parse(t, "{\n // detached\n\n //   description\r\n \"x\": 1,  /* note */\n // tail\n}")
	x := d.At("x")
	c, err := x.Comments()
	if err != nil || !reflect.DeepEqual(c, intact.Comments{Head: []string{"description"}, Line: "note"}) {
		t.Fatal(c, err)
	}
	c, err = d.At().Comments()
	if err != nil || !reflect.DeepEqual(c.Foot, []string{"tail"}) {
		t.Fatal(c, err)
	}
	check(t, d, x.SetHeadComment("changed"), "{\n // detached\n\n //   changed\r\n \"x\": 1,  /* note */\n // tail\n}")
	check(t, d, x.SetLineComment("new"), "{\n // detached\n\n //   changed\r\n \"x\": 1,  /* new */\n // tail\n}")
	check(t, d, x.Delete(), "{\n // detached\n\n // tail\n}")
}

func TestSetCommentsCharacterization(t *testing.T) {
	type C = intact.Comments
	const obj = "{\n  \"a\": 1,\n  \"b\": 2\n}"
	for _, tc := range []struct {
		src  string
		path []any
		c    C
		want string // empty means ErrUnsupported and unchanged source
	}{
		{obj, []any{"b"}, C{Head: []string{"h"}, Line: "l", Foot: []string{"f"}}, ""},
		{obj, []any{"a"}, C{Foot: []string{"f"}}, ""},
		{"{\n  \"a\": 1\n  // f\n  ,\n  \"b\": 2\n}", []any{"a"}, C{Foot: []string{"f", "g"}}, "{\n  \"a\": 1\n  // f\n  // g\n  ,\n  \"b\": 2\n}"},
		{obj, []any{"a"}, C{Line: "l", Foot: []string{"f"}}, ""},
		{"{\n  \"a\": 1 /* x */,\n  \"b\": 2\n}", []any{"a"}, C{Line: "y"}, "{\n  \"a\": 1 /* y */,\n  \"b\": 2\n}"},
		{"{\n  \"a\": 1, // x\n  \"b\": 2\n}", []any{"a"}, C{Line: "y"}, "{\n  \"a\": 1, // y\n  \"b\": 2\n}"},
		{"{\n  \"a\": 1, // x\n  \"b\": 2\n}", []any{"a"}, C{Line: "a*/b"}, "{\n  \"a\": 1, // a*/b\n  \"b\": 2\n}"},
		{"{\n  \"a\": 1, /* x */\n  \"b\": 2\n}", []any{"a"}, C{Line: "a*/b"}, ""},
		{`{"a": 1, "b": 2}`, []any{"a"}, C{Line: "l"}, `{"a": 1 /* l */, "b": 2}`},
		{`{"a": 1, "b": 2}`, []any{"a"}, C{Line: "a*/b"}, ""},
		{`{"a": 1, "b": 2}`, []any{"b"}, C{Head: []string{"h"}}, "{\"a\": 1,\n// h\n\"b\": 2}"},
		{`{"a": 1, "b": 2}`, []any{"b"}, C{Line: "l"}, `{"a": 1, "b": 2 /* l */}`},
		{"{\n  // h1\n  // h2\n  \"a\": 1 // l\n  // f1\n}", []any{"a"}, C{Head: []string{"h1"}}, "{\n  // h1\n  \"a\": 1\n  // f1\n}"},
		{"{\n  // h1\n  // h2\n  \"a\": 1 // l\n}", []any{"a"}, C{Head: []string{"x", "h2", "h3"}, Line: "l"}, "{\n  // x\n  // h2\n  // h3\n  \"a\": 1 // l\n}"},
		{"{\n  /* h1 */\n  \"a\": 1\n}", []any{"a"}, C{Head: []string{"a */ b"}}, ""},
		{"{\n  /* h1 */ \"a\": 1\n}", []any{"a"}, C{}, "{\n  \"a\": 1\n}"},
		{"[\n  1,\n  2\n]", []any{0}, C{Head: []string{"h"}, Line: "l"}, "[\n  // h\n  1, // l\n  2\n]"},
		{"[\n  1,\n  2\n]", []any{1}, C{Head: []string{"h"}, Line: "l", Foot: []string{"f"}}, ""},
		{"[1, 2]", []any{1}, C{Head: []string{"h"}}, "[1,\n// h\n2]"},
		{"[1,\t 2]", []any{1}, C{Head: []string{"h"}}, "[1,\n// h\n2]"},
		{"[1, 2]", []any{0}, C{Foot: []string{"f"}}, ""},
		{"[1 /* f */, 2]", []any{0}, C{Foot: []string{"g", "h"}}, ""},
		{"[\n  1, // l\n  2\n]", []any{0}, C{Line: "l", Foot: []string{"f"}}, ""},
		{`{"a": [1, 2]}`, []any{"a"}, C{Foot: []string{"f"}}, "{\"a\": [1, 2\n// f\n]}"},
		{"{\n  \"a\": [\n    1\n  ]\n}", []any{"a"}, C{Foot: []string{"f"}}, "{\n  \"a\": [\n    1\n    // f\n  ]\n}"},
		{"{\n  \"a\": []\n}", []any{"a"}, C{Foot: []string{"f"}}, "{\n  \"a\": [\n    // f\n  ]\n}"},
		{"{\n  \"a\": {} // f\n}", []any{"a"}, C{Foot: []string{"f", "g"}}, "{\n  \"a\": {\n    // f\n    // g\n  }\n}"},
		{"{\n  \"a\": 1\n} // l\n// f\n", nil, C{Head: []string{"h"}, Line: "m", Foot: []string{"g", "z"}}, "// h\n{\n  \"a\": 1\n} // m\n// g\n// z\n"},
		{`{"a": 1}`, nil, C{Head: []string{"h"}, Line: "l", Foot: []string{"f"}}, "// h\n{\"a\": 1} /* l */\n// f"},
		{"{\"a\": 1}\n", nil, C{Foot: []string{"f"}}, "{\"a\": 1}\n// f\n"},
		{"{\r\n  \"a\": 1\r\n} // l\r\n", nil, C{Line: "l", Foot: []string{"f"}}, "{\r\n  \"a\": 1\r\n} // l\r\n// f\r\n"},
		{"[1]", nil, C{Foot: []string{"f"}}, "[1]\n// f"},
		{"// h\n{\"a\": 1} // l\n// f", nil, C{}, `{"a": 1}`},
		{"1", nil, C{Foot: []string{"f"}}, "1\n// f"},
		{"1 // l", nil, C{Foot: []string{"f"}}, "1\n// f"},
		{"{\n  \"a\": 1 // l\n  // f\n}", []any{"a"}, C{Foot: []string{"g", "h"}}, ""},
		{"{\"a\": 1\n  // f\n}", nil, C{}, "{\"a\": 1\n}"},
		{"{\"a\": 1 /* f */ /* g */}", nil, C{Foot: []string{"F"}}, "{\"a\": 1 /* f */ /* F */}"},
		{"[1, /* a */ /* b */ 2]", []any{1}, C{Head: []string{"b"}}, "[1, /* a */ /* b */\n// b\n2]"},
		{"[1, /* a */ /* b */ 2]", []any{0}, C{Foot: []string{"x"}}, ""},
		{"{\"a\": 1 /* f */ /* g */ }", nil, C{}, "{\"a\": 1 /* f */ }"},
		{"{\"a\": 1, /* g */ }", nil, C{Head: []string{"h"}}, "// h\n{\"a\": 1, /* g */ }"},
	} {
		d := parse(t, tc.src)
		err := d.At(tc.path...).SetComments(tc.c)
		if tc.want == "" {
			if !errors.Is(err, intact.ErrUnsupported) {
				t.Fatalf("%q %v: got %v, want ErrUnsupported", tc.src, tc.path, err)
			}
			check(t, d, nil, tc.src)
			continue
		}
		check(t, d, err, tc.want)
		got, err := d.At(tc.path...).Comments()
		if err != nil || !commentsEqual(got, tc.c) {
			t.Fatalf("%q %v: read back %#v (%v), want %#v", tc.src, tc.path, got, err, tc.c)
		}
	}
}

func commentsEqual(a, b intact.Comments) bool {
	return a.Line == b.Line && slices.Equal(a.Head, b.Head) && slices.Equal(a.Foot, b.Foot)
}

func TestCommentKeepsUnicodePadding(t *testing.T) {
	d := parse(t, "{\"a\": 1 /*\u00a0x\u00a0*/}")
	check(t, d, d.At("a").SetLineComment("y"), "{\"a\": 1 /*\u00a0y\u00a0*/}")
}
