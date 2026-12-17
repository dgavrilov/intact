package toml_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/toml"
)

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

type editCase struct {
	name string
	src  string
	path []any
	edit func(n toml.Node) error
	want string
	err  error
}

func set(v any) func(toml.Node) error { return func(n toml.Node) error { return n.Set(v) } }

func del(n toml.Node) error { return n.Delete() }

func comments(c intact.Comments) func(toml.Node) error {
	return func(n toml.Node) error { return n.SetComments(c) }
}

func runEdits(t *testing.T, cases []editCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := parse(t, tc.src)
			err := tc.edit(d.At(tc.path...))
			if tc.err != nil {
				if !errors.Is(err, tc.err) {
					t.Fatalf("got error %v, want %v", err, tc.err)
				}
				exact(t, d, tc.src)
				return
			}
			must(t, err)
			exact(t, d, tc.want)
		})
	}
}

func TestReplaceGroup(t *testing.T) {
	runEdits(t, []editCase{
		{"table with map", "# head\n[t] # line\na=1\nb=2\n[u]\nc=3\n", []any{"t"}, set(map[string]any{"z": 1, "y": "s"}),
			"# head\n[t] # line\ny = \"s\"\nz = 1\n[u]\nc=3\n", nil},
		{"table with empty map", "# head\r\n[t]\r\na=1\r\n", []any{"t"}, set(map[string]any{}), "# head\r\n[t]\r\n", nil},
		{"table with subtable", "# head\n[t]\na=1\n[t.sub]\nb=2\n[u]\n", []any{"t"}, set(map[string]any{"k": []any{1}}),
			"# head\n[t]\nk = [1]\n[u]\n", nil},
		{"table with slice", "# head\n[t]\na=1\n", []any{"t"}, set([]any{1, 2}), "t = [1, 2]\n", nil},
		{"table with bad map", "# head\n[t]\na=1\n", []any{"t"}, set(map[string]any{"bad": struct{}{}}), "", intact.ErrUnsupported},
		{"implicit table", "top=0\n[t.a]\nx=1\n[t.b]\ny=2\n", []any{"t"}, set(map[string]any{"k": 1}), "top=0\nt={k = 1}\n", nil},
		{"array of tables with slice", "top=0\n[[arr]]\nx=1\n# second\n[[arr]]\nx=2\n", []any{"arr"},
			set([]any{map[string]any{"x": 3}}), "top=0\narr=[{x = 3}]\n", nil},
		{"array of tables with map", "top=0\n[[arr]]\nx=1\n[[arr]]\nx=2\n", []any{"arr"}, set(map[string]any{"x": 3}),
			"top=0\narr={x = 3}\n", nil},
		{"element with map", "top=0\n[[arr]]\nx=1\n", []any{"arr", 0}, set(map[string]any{"y": 5}), "top=0\n[[arr]]\ny = 5\n", nil},
		{"element with scalar", "top=0\n[[arr]]\nx=1\n", []any{"arr", 0}, set(5), "", intact.ErrTypeMismatch},
		{"array of tables with bad slice", "top=0\n[[arr]]\nx=1\n", []any{"arr"}, set([]any{1, struct{}{}}), "", intact.ErrUnsupported},
		{"inline dotted with map", "v={a.b=1, a.c=2, z=3}", []any{"v", "a"}, set(map[string]any{"q": 1}), "v={a={q = 1}, z=3}", nil},
		{"inline dotted with scalar", "v={a.b=1, z=3, a.c=2}", []any{"v", "a"}, set(7), "v={a=7, z=3}", nil},
		{"dotted with map", "a.b=1\na.c=2\nz=3", []any{"a"}, set(map[string]any{"q": 1}), "a={q = 1}\nz=3", nil},
		{"dotted and header", "z=0\na . b = 1\n[a.c]\nd=2\n", []any{"a"}, set("s"), "z=0\na = \"s\"\n", nil},
	})
}

func TestRemoveLayout(t *testing.T) {
	runEdits(t, []editCase{
		{"last", "x=[1,2,3]", []any{"x", 2}, del, "x=[1,2]", nil},
		{"last before trailing comma", "x=[1,2,3,]", []any{"x", 2}, del, "x=[1,2,]", nil},
		{"first", "x=[1, 2, 3]", []any{"x", 0}, del, "x=[2, 3]", nil},
		{"line with comma and comment", "x=[\n  # h\n  1,\n  2, # c\n]", []any{"x", 1}, del, "x=[\n  # h\n  1,\n]", nil},
		{"line with comment", "x=[\n  # h\n  1,\n  2 # c\n]", []any{"x", 1}, del, "x=[\n  # h\n  1,\n]", nil},
		{"line with head", "x=[\n  1, # one\n  # h2\n  2 # c\n]", []any{"x", 0}, del, "x=[\n  # h2\n  2 # c\n]", nil},
		{"spaced last", "x=[ 1 , 2 ]", []any{"x", 1}, del, "x=[ 1  ]", nil},
		{"last with comment", "x=[ 1 ,2 # c\n]", []any{"x", 1}, del, "x=[ 1 \n]", nil},
		{"only", "x=[ 1 ]", []any{"x", 0}, del, "x=[  ]", nil},
		{"inline last", "v={a=1, b=2}", []any{"v", "b"}, del, "v={a=1}", nil},
		{"inline first", "v={a=1, b=2}", []any{"v", "a"}, del, "v={b=2}", nil},
		{"inline dotted split", "v={a.x=1, b=2, a.y=3}", []any{"v", "a"}, del, "v={b=2}", nil},
		{"inline dotted tail", "v={b=2, a.x=1, a.y=3}", []any{"v", "a"}, del, "v={b=2}", nil},
		{"root pair keeps foot", "# h\nk=1\n# foot\n", []any{"k"}, del, "# foot\n", nil},
		{"last table keeps root foot", "# h\n[t]\nk=1\n# tfoot\n[u]\nj=2\n# end\n", []any{"u"}, del, "# h\n[t]\nk=1\n# end\n", nil},
		{"table with foot", "[t]\nk=1\n# tfoot\n\n[u]\nj=2\n", []any{"t"}, del, "\n[u]\nj=2\n", nil},
		{"implicit table", "z=1\n[a.b]\nx=1\n# f\n[a.c]\ny=2\n", []any{"a"}, del, "z=1\n", nil},
		{"dotted", "a.b.c=1\na.d=2\n", []any{"a", "b"}, del, "a.d=2\n", nil},
	})
}

func TestEditsKeepNeighbours(t *testing.T) {
	const src = "# h top\ntop = 1 # top\n# h a\na = [\n  # h 0\n  1, # l 0\n  2, # l 1\n] # a\n\n" +
		"# h t\n[t] # t\nx = 1 # x\n# h y\ny = 2 # y\n# foot t\n\n# h u\n[u]\nk = 1\n[[arr]]\nz = 1\n"
	d := parse(t, src)
	for want, path := range map[string][]any{"[\n  # h 0\n  1, # l 0\n  2, # l 1\n]": {"a"}, "1": {"a", 0}, "2": {"t", "y"}} {
		raw, err := d.At(path...).Raw()
		must(t, err)
		if string(raw) != want {
			t.Fatalf("%v: raw %q", path, raw)
		}
	}
	must(t, d.At("t", "x").Set(5))
	must(t, d.At("t", "w").Set(6))
	must(t, d.At("a", 0).Delete())
	must(t, d.At("a").Insert(1, 3))
	must(t, d.At("top").Delete())
	must(t, d.At("u", "k").SetLineComment("k"))
	exact(t, d, "# h a\na = [\n  2, # l 1\n  3,\n] # a\n\n"+
		"# h t\n[t] # t\nx = 5 # x\n# h y\ny = 2 # y\nw = 6\n# foot t\n\n# h u\n[u]\nk = 1 # k\n[[arr]]\nz = 1\n")
	// Moves into the pairs of the root, across the blank line or other tables.
	must(t, d.At("t").Set([]any{1}))
	must(t, d.At("arr", 0).Delete())
	exact(t, d, "# h a\na = [\n  2, # l 1\n  3,\n] # a\nt = [1]\narr = []\n\n\n# h u\n[u]\nk = 1 # k\n")
}

func TestImplicitHeaderTable(t *testing.T) {
	runEdits(t, []editCase{
		{"after header", "[a.b.c]\nz = 9\n[a]\ny = 1\n", []any{"a", "b", "k"}, set(1),
			"[a.b.c]\nz = 9\n[a]\ny = 1\n[a.b]\nk = 1\n", nil},
		{"before root foot", "[a.b.c]\nz = 9\n[a]\ny = 1\n# x\n\n# end", []any{"a", "b", "k"}, set(1),
			"[a.b.c]\nz = 9\n[a]\ny = 1\n[a.b]\nk = 1\n# x\n\n# end", nil},
		{"root owner", "top = 0\n[t.a]\nx = 1\n", []any{"t", "k"}, set("v"), "top = 0\n[t.a]\nx = 1\n[t]\nk = \"v\"\n", nil},
		{"deep", "[a]\nb.x = 1\n[a.b.q.w]\n", []any{"a", "b", "q", "k"}, set(1), "[a]\nb.x = 1\n[a.b.q.w]\n[a.b.q]\nk = 1\n", nil},
		{"array element", "[[r]]\n[r.a.b]\nx = 1\n# f\n\n[[r]]\n", []any{"r", 0, "a", "k"}, set(1),
			"[[r]]\n[r.a.b]\nx = 1\n# f\n\n[r.a]\nk = 1\n\n[[r]]\n", nil},
		{"dotted sibling", "[a]\nb.x = 1\n[a.b.c]\n", []any{"a", "b", "k"}, set(1), "[a]\nb.x = 1\nb.k = 1\n[a.b.c]\n", nil},
	})
	d := parse(t, "[a.b.c]\nz = 9\n[a]\ny = 1\n")
	must(t, d.At("a", "b", "k").Set(1))
	if k, err := d.At("a", "b", "k").AsInt(); k != 1 || err != nil {
		t.Fatal(k, err)
	}
	if z, err := d.At("a", "b", "c", "z").AsInt(); z != 9 || err != nil {
		t.Fatal(z, err)
	}
}
