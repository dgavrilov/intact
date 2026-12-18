package ini_test

import (
	"slices"
	"testing"

	"github.com/dgavrilov/intact"
)

func TestCommentPaddingAndMixedEndings(t *testing.T) {
	const src = "\t#\tfirst \t\r\n ;second\t\n  [a]\t;  \u00a0note\u00a0 \t\r\nx=1\n  ;\ttail\t \r\n#last  "
	d := parse(t, src)
	n := d.At("a")
	c, err := n.Comments()
	must(t, err)
	if !slices.Equal(c.Head, []string{"first", "second"}) || c.Line != "\u00a0note\u00a0" ||
		!slices.Equal(c.Foot, []string{"tail", "last"}) {
		t.Fatalf("comments: %#v", c)
	}
	must(t, n.SetComments(c))
	exact(t, d, src)
	must(t, n.SetComments(intact.Comments{
		Head: []string{"one", "two"},
		Line: "new",
		Foot: []string{"three", "four"},
	}))
	exact(t, d, "\t#\tone \t\r\n ;two\t\n  [a]\t;  new \t\r\nx=1\n  ;\tthree\t \r\n#four  ")
	must(t, n.SetComments(intact.Comments{}))
	exact(t, d, "  [a]\r\nx=1")
}

func TestBlankComments(t *testing.T) {
	d := parse(t, "#\t \r\n;\n[a] #\t \r\n\t;  \n")
	n := d.At("a")
	c, err := n.Comments()
	must(t, err)
	if !slices.Equal(c.Head, []string{"", ""}) || c.Line != "" || !slices.Equal(c.Foot, []string{""}) {
		t.Fatalf("blank comments: %#v", c)
	}
	must(t, n.SetHeadComment("head", ""))
	exact(t, d, "#\t head\r\n;\n[a] #\t \r\n\t;  \n")
	must(t, n.SetLineComment("line"))
	must(t, n.SetFootComment("foot"))
	exact(t, d, "#\t head\r\n;\n[a] #\t line\r\n\t;  foot\n")
	must(t, n.SetHeadComment(""))
	must(t, n.SetFootComment(""))
	exact(t, d, "#\t \r\n[a] #\t line\r\n\t;  \n")
	must(t, n.SetComments(intact.Comments{}))
	exact(t, d, "[a]\r\n")
}

func TestSectionHeadTakesPriorityOverPreviousFoot(t *testing.T) {
	d := parse(t, "[a]\r\nx=1\r\n\t# head \t\n[b]\n; tail\n")
	a, b := d.At("a"), d.At("b")
	if f := footOf(t, d, "a"); len(f) != 0 {
		t.Fatalf("next head claimed as foot: %q", f)
	}
	c, err := b.Comments()
	must(t, err)
	if !slices.Equal(c.Head, []string{"head"}) || !slices.Equal(c.Foot, []string{"tail"}) {
		t.Fatalf("second section: %#v", c)
	}
	must(t, a.SetFootComment("left"))
	must(t, b.SetHeadComment("right"))
	exact(t, d, "[a]\r\nx=1\r\n; left\r\n\r\n\t# right \t\n[b]\n; tail\n")
	must(t, b.SetHeadComment())
	exact(t, d, "[a]\r\nx=1\r\n; left\r\n\r\n[b]\n; tail\n")
	must(t, a.SetFootComment())
	exact(t, d, "[a]\r\nx=1\r\n\r\n[b]\n; tail\n")
}

func TestKeyCommentReplacementAndRemoval(t *testing.T) {
	d := parse(t, "[a]\n  x = 'v'\t#\told \t\r\ny=2\n")
	n := d.At("a", "x")
	must(t, n.SetLineComment("new"))
	exact(t, d, "[a]\n  x = 'v'\t#\tnew \t\r\ny=2\n")
	must(t, n.SetLineComment(""))
	exact(t, d, "[a]\n  x = 'v'\r\ny=2\n")
}
