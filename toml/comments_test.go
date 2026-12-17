package toml_test

import (
	"slices"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/toml"
)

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
