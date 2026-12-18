package yaml

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

func streamTree(t *testing.T, src string) *core.Item {
	t.Helper()
	root, err := readStream([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestStreamScalars(t *testing.T) {
	t.Parallel()
	const src = "%YAML 1.2\n---\nv: [~, false, TRUE, 012, 0x10, 0o12, 1e2, .5, 'true', !!str 3, 2020-01-02, !!float 2]\n" +
		"date: !!timestamp 2020-01-02 10:04:05.5 +3\nempty:\n---\nother: 3\n"
	root := streamTree(t, src)
	if root.Kind != intact.Object || !slices.Equal(root.Keys, []string{"v", "date", "empty"}) || root.Children[2].Kind != intact.Null {
		t.Fatalf("unexpected first document: %+v", root)
	}
	list := root.Children[0]
	want := []any{nil, false, true, int64(12), int64(16), int64(10), 100.0, 0.5, "true", "3", "2020-01-02", 2.0}
	if list.Kind != intact.Array || len(list.Children) != len(want) {
		t.Fatalf("list: %+v", list)
	}
	for i, v := range want {
		if got := list.Children[i].Scalar; got != v {
			t.Errorf("value %d: got %#v (%T), want %#v (%T)", i, got, got, v, v)
		}
	}
	date := root.Children[1].Scalar.(time.Time)
	if _, offset := date.Zone(); offset != 10800 || date.Hour() != 10 || date.Nanosecond() != 500000000 {
		t.Fatal(date)
	}
}

func TestStreamAliases(t *testing.T) {
	t.Parallel()
	const src = "key: &n name\nbase: &x {*n : [1, 2]}\ncopy: *x # separate\nnew: &x hello\nlast: *x\n"
	root := streamTree(t, src)
	base, alias := root.Children[1], root.Children[2]
	if !slices.Equal(alias.Keys, []string{"name"}) || alias.Children[0] != base.Children[0] || !base.Meta.(*streamSite).pinned {
		t.Fatal("alias did not reference the completed mapping")
	}
	if src[alias.Start:alias.End] != "*x" || src[alias.From:alias.To] != "copy: *x # separate\n" || root.Children[4].Scalar != "hello" {
		t.Fatal("incorrect alias range or binding")
	}
}

func TestStreamRanges(t *testing.T) {
	t.Parallel()
	const src = "# head\nключ: 'ёж' # line\nlist:\r\n  - one\r\n  - two # note\r\nflow: [\n  1, # c\n  2\n  ]\n? key\n: {k: v}\n"
	root := streamTree(t, src)
	list, flow := root.Children[1], root.Children[2]
	for _, tc := range []struct {
		item *core.Item
		want string
	}{
		{root.Children[0], "# head\nключ: 'ёж' # line\n"},
		{list, "list:\r\n  - one\r\n  - two # note\r\n"},
		{list.Children[1], "  - two # note\r\n"},
		{flow.Children[0], "  1, # c\n"},
		{flow.Children[1], "  2\n"},
		{root.Children[3], "? key\n: {k: v}\n"},
		{root.Children[3].Children[0], "k: v"},
	} {
		if got := src[tc.item.From:tc.item.To]; got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
	if x := root.Children[0]; src[x.Start:x.End] != "'ёж'" {
		t.Fatal("wrong raw value")
	}
}

func TestStreamFoot(t *testing.T) {
	t.Parallel()
	const src = "a:\n  b: 1\n  # inner\n# outer\n"
	root := streamTree(t, src)
	for item, want := range map[*core.Item]string{root: "# outer", root.Children[0]: "# inner"} {
		info, ok := item.Meta.(*streamSite)
		if !ok || len(info.foot) != 1 || src[info.foot[0].Start:info.foot[0].End] != want {
			t.Errorf("missing %q: %+v", want, info)
		}
	}
	const comments = "# detached\n\n# foot\n"
	empty := streamTree(t, comments)
	foot := empty.Meta.(*streamSite).foot
	if empty.Start != -1 || len(foot) != 1 || comments[foot[0].Start:foot[0].End] != "# foot" {
		t.Fatal(foot)
	}
}

func TestStreamErrorPositions(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]string{
		"a: 1\nb: [\n": "YAML: line 3, column 1: while parsing a flow node: did not find expected node content",
		"a: 1\na: 2":   `YAML: line 2, column 1: duplicate key "a"`,
		"ключ: *x":     `YAML: line 1, column 7: unknown anchor "x"`,
		"a: 1\rb: *x":  `YAML: line 2, column 4: unknown anchor "x"`,
		"a\x00b":       "YAML: line 1, column 2: NUL character",
		"- [a]: v":     "YAML: line 1, column 3: unsupported operation: key is not a string",
	} {
		if _, err := readStream([]byte(src)); err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %s", src, err, want)
		}
	}
}

// Only aliases have a value budget. A plain document is limited by its size.
func TestStreamManyValues(t *testing.T) {
	t.Parallel()
	const n = 150_000
	root := streamTree(t, "["+strings.Repeat("0,", n-1)+"0]")
	if len(root.Children) != n {
		t.Fatalf("got %d values", len(root.Children))
	}
}

func TestStreamInvalid(t *testing.T) {
	t.Parallel()
	var expansion strings.Builder
	expansion.WriteString("v0: &a0 [1]\n")
	for i := 1; i < 17; i++ {
		fmt.Fprintf(&expansion, "v%d: &a%d [*a%d, *a%d]\n", i, i, i-1, i-1)
	}
	for _, src := range []string{"a: [", "a: 1\n---\nb: [", "a: 1\n'a': 2", "a: &k foo\nb: {foo: 1, *k : 2}", "123: v", "? [a, b]\n: v", "a: *unknown", "a: &x [*x]", "x: &x 1\ny: &x [*x]", "v: !custom x", "v: 9223372036854775808", "a: !!timestamp 2023-02-29", "v: !!timestamp 2020-01-01T10:00:00.1234567891Z", "a\x00b", strings.Repeat("[", 258) + strings.Repeat("]", 258), expansion.String()} {
		if _, err := readStream([]byte(src)); err == nil {
			t.Errorf("accepted %.60q", src)
		}
	}
}
