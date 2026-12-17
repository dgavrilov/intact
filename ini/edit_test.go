package ini_test

import (
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
)

func TestReplaceRoot(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
		val             map[string]any
	}{
		{
			name: "nested",
			src:  "top=1\n[a]\nx=1\ny=2\n[b]\nk=v\n",
			val:  map[string]any{"top": "2", "new": "v", "a": map[string]any{"x": "1", "z": "3"}, "c": map[string]any{"m": "n"}},
			want: "top=2\nnew=v\n[a]\nx=1\nz=3\n[c]\nm=n\n",
		},
		{
			name: "empty root",
			src:  "[a]\nx=1\n[b]\ny=2\n",
			val:  map[string]any{"b": map[string]any{}, "a": map[string]any{"x": "1", "n": "2"}, "k": "v"},
			want: "k=v\n[a]\nx=1\nn=2\n[b]\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := parse(t, tc.src)
			must(t, d.At().Set(tc.val))
			exact(t, d, tc.want)
		})
	}
}

func TestReplaceErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		path []any
		val  any
		want error
	}{
		{"section as string", nil, map[string]any{"a": "s"}, intact.ErrTypeMismatch},
		{"key as map", []any{"a"}, map[string]any{"x": map[string]any{"q": "1"}}, intact.ErrTypeMismatch},
		{"new key as map", []any{"a"}, map[string]any{"x": "1", "n": map[string]any{"q": "1"}}, intact.ErrTypeMismatch},
		{"section to string", []any{"a"}, "s", intact.ErrTypeMismatch},
		{"bad key", []any{"a"}, map[string]any{"x": "1", "=": "1"}, intact.ErrInvalidPath},
		{"bad section", nil, map[string]any{"a": map[string]any{"x": "1"}, "b]": map[string]any{}}, intact.ErrInvalidPath},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const src = "[a]\nx=1\n"
			d := parse(t, src)
			if e := d.At(tc.path...).Set(tc.val); !errors.Is(e, tc.want) {
				t.Fatal(e)
			}
			exact(t, d, src)
		})
	}
}

func TestValues(t *testing.T) {
	for _, tc := range []struct {
		src, value, raw, line string
	}{
		{`x="a ""b"" c"`, `a "b" c`, `"a ""b"" c"`, ""},
		{`x='it''s'`, "it's", "'it''s'", ""},
		{`x='a"b'`, `a"b`, `'a"b'`, ""},
		{`x=""`, "", `""`, ""},
		{"x = \"v\"  ; c", "v", `"v"`, "c"},
		{"x=a;b", "a;b", "a;b", ""},
		{"x=a ;b", "a", "a", "b"},
		{"x=a\t#b", "a", "a", "b"},
		{"x= ;c", "", "", "c"},
		{"x=;c", ";c", ";c", ""},
		{"x=  v  ", "v", "v", ""},
		{"x=a ; b ; c", "a", "a", "b ; c"},
	} {
		t.Run(tc.src, func(t *testing.T) {
			n := parse(t, tc.src).At("x")
			v, e := n.AsString()
			must(t, e)
			raw, e := n.Raw()
			must(t, e)
			c, e := n.Comments()
			must(t, e)
			if v != tc.value || string(raw) != tc.raw || c.Line != tc.line {
				t.Fatalf("got %q %q %q", v, raw, c.Line)
			}
		})
	}
	for _, src := range []string{"x=\"v\" z", "x=\"v", "x='v\"", "x='a''"} {
		t.Run(src, func(t *testing.T) {
			if _, e := ini.Parse([]byte(src)); !errors.Is(e, intact.ErrSyntax) {
				t.Fatal(e)
			}
		})
	}
}

func TestComments(t *testing.T) {
	type step struct {
		path []any
		set  func(ini.Node) error
		want string
	}
	line := func(s string) func(ini.Node) error { return func(n ini.Node) error { return n.SetLineComment(s) } }
	head := func(s ...string) func(ini.Node) error {
		return func(n ini.Node) error { return n.SetHeadComment(s...) }
	}
	foot := func(s ...string) func(ini.Node) error {
		return func(n ini.Node) error { return n.SetFootComment(s...) }
	}
	for _, tc := range []struct {
		name, src string
		steps     []step
	}{
		{"line", "[a]\n  x = 1\n  y = 2 # old\n", []step{
			{[]any{"a", "x"}, line("new"), "[a]\n  x = 1 ; new\n  y = 2 # old\n"},
			{[]any{"a", "y"}, line("changed"), "[a]\n  x = 1 ; new\n  y = 2 # changed\n"},
			{[]any{"a", "y"}, line(""), "[a]\n  x = 1 ; new\n  y = 2\n"},
			{[]any{"a"}, line("sec"), "[a] ; sec\n  x = 1 ; new\n  y = 2\n"},
		}},
		{"head", "[a]\n  x = 1\n", []step{
			{[]any{"a", "x"}, head("h1", "h2"), "[a]\n  ; h1\n  ; h2\n  x = 1\n"},
			{[]any{"a"}, head("s"), "; s\n[a]\n  ; h1\n  ; h2\n  x = 1\n"},
		}},
		{"head prefix", "[a]\n  #  h1\n  #  h2\n  x = 1\n", []step{
			{[]any{"a", "x"}, head("n1", "n2", "n3"), "[a]\n  #  n1\n  #  n2\n  #  n3\n  x = 1\n"},
			{[]any{"a", "x"}, head(), "[a]\n  x = 1\n"},
		}},
		{"inner foot", "[a]\ny=2\n[b]\nz=3\n", []step{
			{[]any{"a"}, foot("f"), "[a]\ny=2\n; f\n\n[b]\nz=3\n"},
		}},
		{"foot", "[a]\ny=2\n[b]\nz=3\n", []step{
			{[]any{"b"}, foot("f", "g"), "[a]\ny=2\n[b]\nz=3\n; f\n; g\n"},
		}},
		{"foot without break", "[a]\ny=2", []step{
			{[]any{"a"}, foot("f"), "[a]\ny=2\n; f"},
		}},
		{"foot crlf", "[a]\r\ny=2\r\n# old\r\n# old2\r\n", []step{
			{[]any{"a"}, foot("n"), "[a]\r\ny=2\r\n# n\r\n"},
			{[]any{"a"}, foot(), "[a]\r\ny=2\r\n"},
		}},
		{"root foot", "x=1\n", []step{
			{nil, foot("end"), "x=1\n; end\n"},
		}},
		{"all", "x=1\n[a] # s\n# h\ny=2\n# f\n", []step{
			{[]any{"a"}, func(n ini.Node) error {
				return n.SetComments(intact.Comments{Head: []string{"H"}, Line: "L", Foot: []string{"F1", "F2"}})
			}, "x=1\n; H\n[a] # L\n# h\ny=2\n# F1\n# F2\n"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := parse(t, tc.src)
			for _, s := range tc.steps {
				must(t, s.set(d.At(s.path...)))
				exact(t, d, s.want)
			}
		})
	}
}

func TestCommentErrors(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		path      []any
		set       func(ini.Node) error
	}{
		{"root head", "x=1\n[a]\ny=2\n", nil, func(n ini.Node) error { return n.SetHeadComment("h") }},
		{"root line", "x=1\n[a]\ny=2\n", nil, func(n ini.Node) error { return n.SetLineComment("h") }},
		{"key foot", "x=1\n[a]\ny=2\n", []any{"x"}, func(n ini.Node) error { return n.SetFootComment("f") }},
		{"root foot without keys", "; h\n\n[a]\ny=2\n", nil, func(n ini.Node) error { return n.SetFootComment("f") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := parse(t, tc.src)
			if e := tc.set(d.At(tc.path...)); !errors.Is(e, intact.ErrUnsupported) {
				t.Fatal(e)
			}
			exact(t, d, tc.src)
		})
	}
}
