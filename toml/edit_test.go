package toml_test

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/toml"
	gotoml "github.com/pelletier/go-toml/v2"
)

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

func TestRenderValues(t *testing.T) {
	date := gotoml.LocalDate{Year: 2026, Month: 12, Day: 16}
	clock := gotoml.LocalTime{Hour: 1, Minute: 2, Second: 3, Nanosecond: 500000000, Precision: 3}
	badClock := gotoml.LocalTime{Precision: -1}
	fineClock := gotoml.LocalTime{Nanosecond: 120000}
	badDay := gotoml.LocalDate{Year: 2023, Month: 4, Day: 31}
	badHour := gotoml.LocalTime{Hour: 24}
	x := []any{"x"}
	runEdits(t, []editCase{
		{"escapes", "x=1", x, set("a\"b\\\n\x7f\x01"), `x="a\"b\\\n\u007f\u0001"`, nil},
		{"literal with quote", "x='a'", x, set("it's"), `x="it's"`, nil},
		{"html characters", "x=1", x, set("a?b=1&c=<d>\n"), `x="a?b=1&c=<d>\n"`, nil},
		{"literal with tab", "x='a'", x, set("tab\there"), "x='tab\there'", nil},
		{"literal with control", "x='a'", x, set("ctl\x01"), `x="ctl\u0001"`, nil},
		{"literal with DEL", "x='a'", x, set("del\x7f"), `x="del\u007f"`, nil},
		{"integer", "x=1", x, set(-5), "x=-5", nil},
		{"bool", "x=1", x, set(false), "x=false", nil},
		{"whole float", "x=1", x, set(2.0), "x=2.0", nil},
		{"large float", "x=1", x, set(1.5e300), "x=1.5e+300", nil},
		{"small float", "x=1", x, set(1e-7), "x=1e-07", nil},
		{"nan", "x=1", x, set(math.NaN()), "x=nan", nil},
		{"inf", "x=1", x, set(math.Inf(1)), "x=inf", nil},
		{"negative inf", "x=1", x, set(math.Inf(-1)), "x=-inf", nil},
		{"offset date-time", "x=1", x, set(time.Date(2026, 1, 2, 3, 4, 5, 6000, time.FixedZone("", 5*3600+30*60))),
			"x=2026-01-02T03:04:05.000006+05:30", nil},
		{"second offset", "x=1", x, set(time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("", 30))), "", intact.ErrUnsupported},
		{"year out of range", "x=1", x, set(time.Date(10000, 1, 2, 3, 4, 5, 0, time.UTC)), "", intact.ErrOutOfRange},
		{"local date", "x=1", x, set(date), "x=2026-12-16", nil},
		{"local time", "x=1", x, set(clock), "x=01:02:03.500", nil},
		{"time precision", "x=1", x, set(gotoml.LocalTime{Hour: 1, Precision: 10}), "", intact.ErrOutOfRange},
		{"auto precision", "x=1", x, set(gotoml.LocalTime{Hour: 1, Nanosecond: 500000000}), "x=01:00:00.5", nil},
		{"auto precision date-time", "x=1", x, set(gotoml.LocalDateTime{LocalDate: date, LocalTime: fineClock}), "x=2026-12-16T00:00:00.00012", nil},
		{"auto precision in array", "x=1", x, set([]any{gotoml.LocalTime{Nanosecond: 1}}), "x=[00:00:00.000000001]", nil},
		{"precision drops digits", "x=1", x, set(gotoml.LocalTime{Nanosecond: 500000001, Precision: 3}), "", intact.ErrOutOfRange},
		{"local date-time", "x=1", x, set(gotoml.LocalDateTime{LocalDate: date, LocalTime: clock}), "x=2026-12-16T01:02:03.500", nil},
		{"date-time precision", "x=1", x, set(gotoml.LocalDateTime{LocalDate: date, LocalTime: badClock}), "", intact.ErrOutOfRange},
		{"nested", "x=1", x, set([]any{[]any{1, "a"}, map[string]any{"b c": []any{}, "d": map[string]any{}}}),
			`x=[[1, "a"], {"b c" = [], d = {}}]`, nil},
		{"bad element", "x=1", x, set([]any{1, struct{}{}}), "", intact.ErrUnsupported},
		{"number field", "x=1", x, set(map[string]any{"a": json.Number("1")}), "x={a = 1}", nil},
		{"number", "x=1", x, set(json.Number("2")), "x=2", nil},
		{"invalid day", "x=1", x, set(gotoml.LocalDate{Year: 2024, Month: 2, Day: 31}), "", intact.ErrOutOfRange},
		{"leap day", "x=1", x, set(gotoml.LocalDate{Year: 2024, Month: 2, Day: 29}), "x=2024-02-29", nil},
		{"invalid month", "x=1", x, set(gotoml.LocalDate{Year: 2024, Month: 13, Day: 1}), "", intact.ErrOutOfRange},
		{"date year", "x=1", x, set(gotoml.LocalDate{Year: 10000, Month: 1, Day: 1}), "", intact.ErrOutOfRange},
		{"negative year", "x=1", x, set(gotoml.LocalDate{Year: -1, Month: 1, Day: 1}), "", intact.ErrOutOfRange},
		{"hour", "x=1", x, set(gotoml.LocalTime{Hour: 24}), "", intact.ErrOutOfRange},
		{"minute", "x=1", x, set(gotoml.LocalTime{Minute: 60}), "", intact.ErrOutOfRange},
		{"second", "x=1", x, set(gotoml.LocalTime{Second: 60}), "", intact.ErrOutOfRange},
		{"nanosecond", "x=1", x, set(gotoml.LocalTime{Nanosecond: 1e9, Precision: 9}), "", intact.ErrOutOfRange},
		{"negative nanosecond", "x=1", x, set(gotoml.LocalTime{Nanosecond: -1, Precision: 9}), "", intact.ErrOutOfRange},
		{"date-time day", "x=1", x, set(gotoml.LocalDateTime{LocalDate: badDay, LocalTime: clock}), "", intact.ErrOutOfRange},
		{"date-time hour", "x=1", x, set(gotoml.LocalDateTime{LocalDate: date, LocalTime: badHour}), "", intact.ErrOutOfRange},
		{"struct", "x=1", x, set(struct{ A int }{1}), "", intact.ErrUnsupported},
	})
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

func TestCommentLayout(t *testing.T) {
	runEdits(t, []editCase{
		{"add head", "a=1\nb=2", []any{"b"}, comments(intact.Comments{Head: []string{"x", "y"}}), "a=1\n# x\n# y\nb=2", nil},
		{"drop head", "a=1\r\n# old\r\nb=2\r\n", []any{"b"}, comments(intact.Comments{}), "a=1\r\nb=2\r\n", nil},
		{"inline head", "x={a=1, b=2}", []any{"x", "b"}, comments(intact.Comments{Head: []string{"h"}}), "", intact.ErrUnsupported},
		{"drop line", "a=1 # c\n", []any{"a"}, comments(intact.Comments{}), "a=1\n", nil},
		{"add line", "a=1\n", []any{"a"}, comments(intact.Comments{Line: "new"}), "a=1 # new\n", nil},
		{"add line at end", "a=1", []any{"a"}, comments(intact.Comments{Line: "new"}), "a=1 # new", nil},
		{"line before element", "x=[1, 2]", []any{"x", 0}, comments(intact.Comments{Line: "n"}), "", intact.ErrUnsupported},
		{"line after comma", "x=[\n  1,\n]", []any{"x", 0}, comments(intact.Comments{Line: "n"}), "x=[\n  1, # n\n]", nil},
		{"add array foot", "x=[\n  1,\n]", []any{"x"}, comments(intact.Comments{Foot: []string{"f1", "f2"}}),
			"x=[\n  1,\n  # f1\n  # f2\n]", nil},
		{"drop array foot", "x=[\n  1,\n  # old\n]", []any{"x"}, comments(intact.Comments{}), "x=[\n  1,\n]", nil},
		{"single-line array foot", "x=[1]", []any{"x"}, comments(intact.Comments{Foot: []string{"f"}}), "", intact.ErrUnsupported},
		{"scalar foot", "x=1", []any{"x"}, comments(intact.Comments{Foot: []string{"f"}}), "", intact.ErrUnsupported},
		{"add table foot", "[t]\na=1\n[u]\nb=2\n", []any{"t"}, comments(intact.Comments{Foot: []string{"f"}}),
			"[t]\na=1\n# f\n\n[u]\nb=2\n", nil},
		{"replace table foot", "[t]\na=1\n# old\n\n[u]\nb=2\n", []any{"t"}, comments(intact.Comments{Foot: []string{"n"}}),
			"[t]\na=1\n# n\n\n[u]\nb=2\n", nil},
		{"root foot", "a=1", nil, comments(intact.Comments{Foot: []string{"end"}}), "a=1\n# end", nil},
		{"root foot with EOL", "a=1\n", nil, comments(intact.Comments{Foot: []string{"end"}}), "a=1\n# end\n", nil},
		{"all", "# h\n[t] # l\na=1\n[u]\n", []any{"t"}, comments(intact.Comments{Head: []string{"H"}, Line: "L", Foot: []string{"F"}}),
			"# H\n[t] # L\na=1\n# F\n\n[u]\n", nil},
	})
}

func TestRootFoot(t *testing.T) {
	foot := func(lines ...string) func(toml.Node) error {
		return func(n toml.Node) error { return n.SetFootComment(lines...) }
	}
	runEdits(t, []editCase{
		{"after table", "[t]\na = 1\n", nil, foot("end"), "[t]\na = 1\n# end\n", nil},
		{"keeps detached", "# license\n\n[t]\na = 1\n", nil, foot("end"), "# license\n\n[t]\na = 1\n# end\n", nil},
		{"replace at end", "[t]\na = 1\n# old\n", nil, foot("new"), "[t]\na = 1\n# new\n", nil},
		{"last block", "a = 1\n# x\n\n# old\n\n", nil, foot("new"), "a = 1\n# x\n\n# new\n\n", nil},
		{"drop", "[t]\na = 1\n# old\n", nil, foot(), "[t]\na = 1\n", nil},
		{"root keys before table", "a = 1\n# rf\n\n[t]\nb = 2", nil, foot("end"), "a = 1\n# rf\n\n[t]\nb = 2\n# end", nil},
		{"only comments", "# a\n", nil, foot("b"), "# b\n", nil},
		{"last table", "[t]\na = 1\n", []any{"t"}, foot("end"), "", intact.ErrUnsupported},
	})
	for _, tc := range []struct {
		src        string
		path       []any
		root, node []string
	}{
		{"# license\n\n[t]\na = 1\n", []any{"t"}, nil, nil},
		{"[t]\na = 1\n# end\n", []any{"t"}, []string{"end"}, nil},
		{"a = 1\n# rf\n\n[t]\nb = 2\n\n# end", []any{"t"}, []string{"end"}, nil},
		{"[t]\na = 1\n# tf\n\n[u]\n# end\n", []any{"t"}, []string{"end"}, []string{"tf"}},
		{"x = '''\n# s'''\n", []any{"x"}, nil, nil},
	} {
		d := parse(t, tc.src)
		root, err := d.At().Comments()
		must(t, err)
		node, err := d.At(tc.path...).Comments()
		must(t, err)
		if !slices.Equal(root.Foot, tc.root) || !slices.Equal(node.Foot, tc.node) {
			t.Fatalf("%q: root %q, node %q", tc.src, root.Foot, node.Foot)
		}
	}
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
