package jsonc_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc"
)

func parse(t *testing.T, src string) *jsonc.Document {
	t.Helper()
	d, err := jsonc.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func check(t *testing.T, d *jsonc.Document, err error, want string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	out, err := d.Bytes()
	if err != nil || string(out) != want {
		t.Fatalf("got %q (%v), want %q", out, err, want)
	}
}

func TestLiteralKeys(t *testing.T) {
	const src = `/* pre */ {"\u0061.b" /* key */ : /* v */ 1.00e+2, "x":null,}`
	d := parse(t, src)
	n := d.At("a.b")
	if raw, err := n.Raw(); err != nil || string(raw) != "1.00e+2" {
		t.Fatal(string(raw), err)
	}
	check(t, d, n.Set(100.0), src)
	check(t, d, n.Set(2.0), `/* pre */ {"\u0061.b" /* key */ : /* v */ 2.0, "x":null,}`)
	if n.Kind() != intact.Float {
		t.Fatal(n.Kind())
	}
	check(t, d, n.Rename(`"/`), `/* pre */ {"\"/" /* key */ : /* v */ 2.0, "x":null,}`)
	check(t, d, d.At("new").Set(nil), `/* pre */ {"\"/" /* key */ : /* v */ 2.0, "x":null, "new":null,}`)
}

func TestStrictAndDuplicates(t *testing.T) {
	for _, src := range []string{`{"x": [1,]}`, `/*x*/ {}`, `{"x": 1,}`} {
		parse(t, src)
		if _, err := jsonc.ParseStrict([]byte(src)); !errors.Is(err, intact.ErrSyntax) {
			t.Fatalf("strict parse of %s: %v", src, err)
		}
	}
	if _, err := jsonc.Parse([]byte(`[{"a":1,"\u0061":2}]`)); !errors.Is(err, intact.ErrSyntax) {
		t.Fatal(err)
	}
	d, err := jsonc.ParseStrict([]byte(`[1]`))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.At(0).SetLineComment("no"); !errors.Is(err, intact.ErrUnsupported) {
		t.Fatal(err)
	}
	check(t, d, d.At().Append(false), `[1,false]`)
}

func TestArrayRanges(t *testing.T) {
	const start = "[\r\n\t1, // one,\r\n\t// two\r\n\t2,\r\n\t// end\r\n]"
	d := parse(t, start)
	check(t, d, d.At().Insert(1, 3), "[\r\n\t1, // one,\r\n\t3,\r\n\t// two\r\n\t2,\r\n\t// end\r\n]")
	check(t, d, d.At(1).Delete(), start)
	check(t, d, d.At(1).Delete(), "[\r\n\t1, // one,\r\n\t// end\r\n]")
	check(t, d, d.At().Append(4), "[\r\n\t1, // one,\r\n\t4,\r\n\t// end\r\n]")
	check(t, d, d.At(0).Delete(), "[\r\n\t4,\r\n\t// end\r\n]")
	check(t, d, d.At(0).Delete(), "[\r\n\t// end\r\n]")
}

func TestSeparatorOwnership(t *testing.T) {
	for _, tc := range []struct {
		src, want string
		index     int
	}{
		{`[1, 2, 3]`, `[1, 3]`, 1},
		{`[1, 2, 3]`, `[1, 2]`, 2},
		{`[1, 2, 3,]`, `[1, 2,]`, 2},
		{"[1, // keep\n 2]", "[1 // keep\n]", 1},
		{"[1,\n // detached\n\n // drop\n 2\n]", "[1\n // detached\n\n]", 1},
		{`[1 /* , */, 2]`, `[1 /* , */]`, 1},
		{"[\n1,\n   2\n]", "[\n   2\n]", 0},
	} {
		d := parse(t, tc.src)
		check(t, d, d.At(tc.index).Delete(), tc.want)
	}
}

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
	check(t, d, d.At("c").Set([]float64{1, 2.5}), "{\r\n  \"a\": 1,\r\n  \"b\": 2,\r\n  \"c\": [1.0,2.5]\r\n}\r\n// end")
}

func TestTrailingCommentWithoutNewline(t *testing.T) {
	d := parse(t, `{"x":1} // keep`)
	check(t, d, d.At("x").Set(2), `{"x":2} // keep`)
	check(t, d, d.At().SetLineComment("changed"), `{"x":2} // changed`)
}

func TestAppendAfterBlockLineComment(t *testing.T) {
	d := parse(t, "{\n  \"a\": 1 /* units */\n}")
	check(t, d, d.At("b").Set(2), "{\n  \"a\": 1 /* units */,\n  \"b\": 2\n}")
	wantLine(t, d.At("a"), "units")
	wantLine(t, d.At("b"), "")

	d = parse(t, "[1 /* one */]")
	check(t, d, d.At().Append(2), "[1 /* one */, 2]")
	wantLine(t, d.At(0), "one")
	wantLine(t, d.At(1), "")

	d = parse(t, `{"a": 1, /* c */}`)
	wantLine(t, d.At("a"), "c")
	check(t, d, d.At("b").Set(2), `{"a": 1 /* c */, "b": 2,}`)
	wantLine(t, d.At("a"), "c")
	wantLine(t, d.At("b"), "")

	d = parse(t, "{\n \"x\": 1,  /* note */\n // tail\n}")
	check(t, d, d.At("y").Set(2), "{\n \"x\": 1  /* note */,\n \"y\": 2,\n // tail\n}")
	wantLine(t, d.At("x"), "note")
	if c, err := d.At().Comments(); err != nil || !reflect.DeepEqual(c.Foot, []string{"tail"}) {
		t.Fatal(c, err)
	}
}

func TestAppendBeforeForeignSameLineComment(t *testing.T) {
	for _, src := range []string{`[1 /* x */, /* c */]`, `[1 /* x */ /* y */]`, "[1 /* x */ // y\n]"} {
		d := parse(t, src)
		if err := d.At().Append(2); !errors.Is(err, intact.ErrUnsupported) {
			t.Fatalf("%s: %v", src, err)
		}
		check(t, d, nil, src)
	}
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
