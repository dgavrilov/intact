package toml_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/toml"
)

func parse(t *testing.T, src string) *toml.Document {
	t.Helper()
	d, err := toml.Parse([]byte(src))
	must(t, err)
	return d
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func exact(t *testing.T, d *toml.Document, want string) {
	t.Helper()
	out, err := d.Bytes()
	must(t, err)
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	parse(t, string(out))
}

func TestNativeValues(t *testing.T) {
	const src = "x=[1979-05-27, 07:32:00, 1979-05-27 07:32:00, 1979-05-27T07:32:00Z, 0xFE, 1_000, true]"
	d := parse(t, src)
	x := d.At("x")
	want := []intact.Kind{intact.Date, intact.Time, intact.DateTime, intact.DateTime, intact.Integer, intact.Integer, intact.Bool}
	for i, n := range x.Elements() {
		if n.Kind() != want[i] {
			t.Fatalf("element %d: %v", i, n.Kind())
		}
		v, err := n.Value()
		must(t, err)
		must(t, n.Set(v))
	}
	must(t, x.At(4).Set(254))
	exact(t, d, src)
	must(t, x.At(3).Set(time.Date(2026, 12, 16, 1, 2, 3, 0, time.UTC)))
	must(t, x.At(4).Delete())
	exact(t, d, "x=[1979-05-27, 07:32:00, 1979-05-27 07:32:00, 2026-12-16T01:02:03Z, 1_000, true]")
}

func TestLiteralAndDottedKeys(t *testing.T) {
	d := parse(t, "a . b.x\t= 1\r\n'a'.c=2\n\n# keep\n[a.d]\ns='old'")
	must(t, d.At("a", "b", "x").Rename("x.y"))
	must(t, d.At("a", "b", "z").Set(3))
	must(t, d.At("a").Rename("a/b"))
	exact(t, d, "\"a/b\" . b.\"x.y\"\t= 1\r\n\"a/b\" . b.z\t= 3\r\n'a/b'.c=2\n\n# keep\n[\"a/b\".d]\ns='old'")
	if v, err := d.At("a/b", "b", "x.y").AsInt(); v != 1 || err != nil {
		t.Fatal(v, err)
	}
	must(t, d.At("a/b", "c").Delete())
	must(t, d.At("a/b", "d").Delete())
	must(t, d.At("a/b", "b").Delete())
	if n, err := d.At("a/b").Len(); n != 0 || err != nil {
		t.Fatal(n, err)
	}
}

func TestInlineTables(t *testing.T) {
	d := parse(t, "[\"a.b\"]\n'c.d'= [ {k='[,#]', x=1}, {x=2}] # keep")
	x := d.At("a.b", "c.d")
	raw, err := x.At(0).Raw()
	must(t, err)
	if string(raw) != "{k='[,#]', x=1}" {
		t.Fatalf("raw: %q", raw)
	}
	must(t, x.At(0, "x").Delete())
	must(t, x.At(1, "x").Set(9))
	must(t, x.At(1, "y.z").Set(true))
	exact(t, d, "[\"a.b\"]\n'c.d'= [ {k='[,#]'}, {x=9, \"y.z\"=true}] # keep")
}

func TestArrayTables(t *testing.T) {
	const first = "[[s]]\nx=1\n[[s.sub]]\nx=0\n"
	const rest = "[other]\nz=2\n# second\n[[s]]\nx=2\n[[s.sub]]\nx=3\n[s.sub.opts]\nx=4"
	d := parse(t, first+rest)
	s := d.At("s")
	must(t, s.At(1, "sub", 0, "opts", "x").Set(9))
	must(t, s.At(0).Delete())
	must(t, s.Rename("new"))
	exact(t, d, "[other]\nz=2\n# second\n[[new]]\nx=2\n[[new.sub]]\nx=3\n[new.sub.opts]\nx=9")
	a := d.At("new")
	must(t, a.Insert(0, map[string]int{"x": 1}))
	must(t, a.Append(map[string]int{"x": 3}))
	for i := range 3 {
		if v, err := a.At(i, "x").AsInt(); err != nil || v != int64(i+1) {
			t.Fatal(i, v, err)
		}
	}
	if v, err := a.At(1, "sub", 0, "opts", "x").AsInt(); v != 9 || err != nil {
		t.Fatal(v, err)
	}
}

func TestComments(t *testing.T) {
	const src = "# detached\n\r\n# table\n[t] # marker\n  #old\r\n  a  =  \"old\"\t#  note\n# end"
	d := parse(t, src)
	table := d.At("t")
	c, err := table.Comments()
	must(t, err)
	if !slices.Equal(c.Head, []string{"table"}) || c.Line != "marker" || len(c.Foot) != 0 {
		t.Fatal(c)
	}
	// After the last expression, the comment block is the foot of the root.
	c, err = d.At().Comments()
	must(t, err)
	if !slices.Equal(c.Foot, []string{"end"}) {
		t.Fatal(c)
	}
	a := table.At("a")
	must(t, a.Set("new"))
	must(t, a.SetHeadComment("new"))
	must(t, a.SetLineComment("kept"))
	must(t, d.At().SetFootComment("footer"))
	exact(t, d, "# detached\n\r\n# table\n[t] # marker\n  #new\r\n  a  =  \"new\"\t#  kept\n# footer")
	must(t, a.Delete())
	exact(t, d, "# detached\n\r\n# table\n[t] # marker\n# footer")
}

func TestMultilineStringIsNotAComment(t *testing.T) {
	const prefix = "x='''start\n# text'''\n"
	d := parse(t, prefix+"# attached\ny=1\n")
	c, err := d.At("y").Comments()
	must(t, err)
	if !slices.Equal(c.Head, []string{"attached"}) {
		t.Fatal(c)
	}
	must(t, d.At("y").Delete())
	exact(t, d, prefix)
}

func TestArrayLayout(t *testing.T) {
	d := parse(t, "x = [\r\n  1, # keep\r\n  # drop\r\n  2\r\n  # end\r\n]")
	x := d.At("x")
	must(t, x.At(1).Delete())
	must(t, x.Insert(0, 0))
	must(t, x.Append(2))
	exact(t, d, "x = [\r\n  0,\r\n  1, # keep\r\n  2,\r\n  # end\r\n]")
	c, err := x.Comments()
	must(t, err)
	if !slices.Equal(c.Foot, []string{"end"}) {
		t.Fatal(c)
	}
}

func TestCreateAndReplace(t *testing.T) {
	d, err := toml.New()
	must(t, err)
	must(t, d.At("flag").Set(true))
	must(t, d.At("a.b").Set(map[string]any{"x": []int{1, 3}}))
	x := d.At("a.b", "x")
	must(t, x.Insert(1, 2))
	must(t, x.Append(4))
	must(t, x.At(0).Set(1.0))
	exact(t, d, "flag = true\n\"a.b\" = {x = [1.0, 2, 3, 4]}")
	if x.At(0).Kind() != intact.Float {
		t.Fatal("lost float kind")
	}
	must(t, d.At("a.b").Delete())
	exact(t, d, "flag = true")
}

func TestLastArrayTable(t *testing.T) {
	d := parse(t, "a=1\r\n[[servers]]\r\nid=1")
	must(t, d.At("servers", 0).Delete())
	exact(t, d, "a=1\r\nservers=[]")
	must(t, d.At("servers").Append(map[string]int{"id": 2}))
	if v, err := d.At("servers", 0, "id").AsInt(); v != 2 || err != nil {
		t.Fatal(v, err)
	}
}

func TestInlineDottedKeys(t *testing.T) {
	d := parse(t, "v={x.y=1,z=3}")
	must(t, d.At("v", "x", "k").Set(2))
	must(t, d.At("v", "x").Rename("a.b"))
	exact(t, d, "v={\"a.b\".y=1,z=3,\"a.b\".k=2}")
}

func TestRejections(t *testing.T) {
	for _, src := range []string{"x=1\nx=2", "[a]\n[a]", "a=[1", "d=2024-02-31"} {
		if _, err := toml.Parse([]byte(src)); !errors.Is(err, intact.ErrSyntax) {
			t.Fatal(src, err)
		}
	}
	const src = "x=[1, 2]"
	d := parse(t, src)
	for _, err := range []error{d.At("x").Set(nil), d.At("x", 0).SetLineComment("hides next item")} {
		if !errors.Is(err, intact.ErrUnsupported) {
			t.Fatal(err)
		}
	}
	exact(t, d, src)
}
