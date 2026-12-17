package yaml

import (
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// Nodes are listed in preorder. Object keys and array lengths define the tree.
type readNode struct {
	kind        intact.Kind
	start, end  int
	keys        []string
	length      int
	scalar      any
	head, foot  []string
	line        string
	unsupported bool
}

func TestStreamCompatibility(t *testing.T) {
	t.Parallel()
	for name, tc := range readCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src := []byte(tc.src)
			if tc.wantErr != nil {
				if _, err := Parse(src); !errors.Is(err, tc.wantErr) {
					t.Fatalf("Parse: got %v, want %v", err, tc.wantErr)
				}
				return
			}
			root, err := readStream(src)
			if err != nil {
				t.Fatal(err)
			}
			checkReadTree(t, src, root, tc.nodes)
		})
	}
}

func checkReadTree(t *testing.T, src []byte, root *core.Item, nodes []readNode) {
	t.Helper()
	var walk func(*core.Item, []any)
	walk = func(item *core.Item, path []any) {
		if len(nodes) == 0 {
			t.Fatalf("%v: unexpected node", path)
		}
		want := nodes[0]
		nodes = nodes[1:]
		if item.Kind != want.kind || !slices.Equal(item.Keys, want.keys) ||
			len(item.Children) != len(want.keys)+want.length || !equalScalar(item.Scalar, want.scalar) {
			t.Fatalf("%v: got %v %#v keys=%v children=%d, want %+v", path, item.Kind, item.Scalar, item.Keys, len(item.Children), want)
		}
		if item.Start != want.start || item.End != want.end {
			t.Errorf("%v: raw %d:%d, want %d:%d", path, item.Start, item.End, want.start, want.end)
		}
		got, err := streamComments(src, root, path, item)
		if (err != nil) != want.unsupported || err != nil && !errors.Is(err, intact.ErrUnsupported) ||
			!slices.Equal(want.head, got.Head) || want.line != got.Line || !slices.Equal(want.foot, got.Foot) {
			t.Errorf("%v: comments %+v (%v), want %+v", path, got, err, want)
		}
		for i, child := range item.Children {
			var key any = i
			if item.Kind == intact.Object {
				key = item.Keys[i]
			}
			walk(child, append(path, key))
		}
	}
	walk(root, nil)
	if len(nodes) != 0 {
		t.Fatalf("%d missing nodes", len(nodes))
	}
}

func equalScalar(a, b any) bool {
	switch x := a.(type) {
	case time.Time:
		y, ok := b.(time.Time)
		_, ox := x.Zone()
		_, oy := y.Zone()
		return ok && x.Equal(y) && ox == oy
	case float64:
		y, ok := b.(float64)
		return ok && (math.Float64bits(x) == math.Float64bits(y) || math.IsNaN(x) && math.IsNaN(y))
	}
	return a == b
}

var readCases = map[string]struct {
	src     string
	wantErr error
	nodes   []readNode
}{
	"empty": {src: "", nodes: []readNode{
		{kind: intact.Object, start: -1, end: -1},
	}},
	"empty document": {src: "---\n...\n", nodes: []readNode{
		{kind: intact.Null, start: 4, end: 4},
	}},
	"empty values": {src: "a:\nb: # missing\nc: null\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 23, keys: []string{"a", "b", "c"}},
		{kind: intact.Null, start: 2, end: 2},
		{kind: intact.Null, start: 5, end: 5, line: "missing"},
		{kind: intact.Null, start: 19, end: 23},
	}},
	"empty item": {src: "-\n- value\n", nodes: []readNode{
		{kind: intact.Array, start: 0, end: 9, length: 2},
		{kind: intact.Null, start: 1, end: 1},
		{kind: intact.String, start: 4, end: 9, scalar: "value"},
	}},
	"comment stream": {src: "# detached\r\n\r\n  #  old\r\n", nodes: []readNode{
		{kind: intact.Object, start: -1, end: -1, foot: []string{"old"}},
	}},
	"directives": {src: "%YAML 1.2\n--- # doc\nk: v\n", nodes: []readNode{
		{kind: intact.Object, start: 20, end: 24, keys: []string{"k"}},
		{kind: intact.String, start: 23, end: 24, scalar: "v"},
	}},
	"documents": {src: "---\n'a.b': ['first', 0x10]  # list\r\na: {b: true}\n...\r\n# separator\n---\r\n'a.b': [second] # untouched", nodes: []readNode{
		{kind: intact.Object, start: 4, end: 48, keys: []string{"a.b", "a"}},
		{kind: intact.Array, start: 11, end: 26, length: 2, line: "list"},
		{kind: intact.String, start: 12, end: 19, scalar: "first"},
		{kind: intact.Integer, start: 21, end: 25, scalar: int64(16)},
		{kind: intact.Object, start: 39, end: 48, keys: []string{"b"}},
		{kind: intact.Bool, start: 43, end: 47, scalar: true},
	}},
	"nested": {src: "# detached\n\napp:\r\n  #  field\r\n  value: 'a # b'   #  old\n  # tail\r\nnext: true", nodes: []readNode{
		{kind: intact.Object, start: 12, end: 76, keys: []string{"app", "next"}},
		{kind: intact.Object, start: 32, end: 46, keys: []string{"value"}, foot: []string{"tail"}},
		{kind: intact.String, start: 39, end: 46, scalar: "a # b", head: []string{"field"}, line: "old"},
		{kind: intact.Bool, start: 72, end: 76, scalar: true},
	}},
	"foot": {src: "a:\n  b: 1\n  # inner\n# outer\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 9, keys: []string{"a"}, foot: []string{"outer"}},
		{kind: intact.Object, start: 5, end: 9, keys: []string{"b"}, foot: []string{"inner"}},
		{kind: intact.Integer, start: 8, end: 9, scalar: int64(1)},
	}},
	"header": {src: "# top\nkey: 1 # line\n# foot\n", nodes: []readNode{
		{kind: intact.Object, start: 6, end: 12, keys: []string{"key"}, foot: []string{"foot"}},
		{kind: intact.Integer, start: 11, end: 12, scalar: int64(1), head: []string{"top"}, line: "line"},
	}},
	"list": {src: "list:\n  # h\n  - x # l\n  - y\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 27, keys: []string{"list"}},
		{kind: intact.Array, start: 14, end: 27, length: 2},
		{kind: intact.String, start: 16, end: 17, scalar: "x", head: []string{"h"}, line: "l"},
		{kind: intact.String, start: 26, end: 27, scalar: "y"},
	}},
	"first item": {src: "# head\n- a\n", nodes: []readNode{
		{kind: intact.Array, start: 7, end: 10, length: 1},
		{kind: intact.String, start: 9, end: 10, scalar: "a", head: []string{"head"}},
	}},
	"dash": {src: "list:\n  - # dash\n    value\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 26, keys: []string{"list"}},
		{kind: intact.Array, start: 8, end: 26, length: 1},
		{kind: intact.String, start: 21, end: 26, scalar: "value", line: "dash"},
	}},
	"dash mapping": {src: "list:\n  - # dash\n    k: v # kv\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 25, keys: []string{"list"}},
		{kind: intact.Array, start: 8, end: 25, length: 1},
		{kind: intact.Object, start: 21, end: 25, keys: []string{"k"}, line: "dash"},
		{kind: intact.String, start: 24, end: 25, scalar: "v", line: "kv"},
	}},
	"ambiguous": {src: "list:\n  - # dash\n    value # v\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 26, keys: []string{"list"}},
		{kind: intact.Array, start: 8, end: 26, length: 1},
		{kind: intact.String, start: 21, end: 26, scalar: "value", unsupported: true},
	}},
	"flow": {src: "list: [\n  # h\n  a, # first\n  b # second\n  ]\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 43, keys: []string{"list"}},
		{kind: intact.Array, start: 6, end: 43, length: 2},
		{kind: intact.String, start: 16, end: 17, scalar: "a", head: []string{"h"}, line: "first"},
		{kind: intact.String, start: 29, end: 30, scalar: "b", line: "second"},
	}},
	"inline": {src: "list: [a, b] # l\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 12, keys: []string{"list"}},
		{kind: intact.Array, start: 6, end: 12, length: 2, line: "l"},
		{kind: intact.String, start: 7, end: 8, scalar: "a"},
		{kind: intact.String, start: 10, end: 11, scalar: "b"},
	}},
	"nested flow": {src: "outer: {a: [1, 2], b: {x: false}} # note\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 33, keys: []string{"outer"}},
		{kind: intact.Object, start: 7, end: 33, keys: []string{"a", "b"}, line: "note"},
		{kind: intact.Array, start: 11, end: 17, length: 2},
		{kind: intact.Integer, start: 12, end: 13, scalar: int64(1)},
		{kind: intact.Integer, start: 15, end: 16, scalar: int64(2)},
		{kind: intact.Object, start: 22, end: 32, keys: []string{"x"}},
		{kind: intact.Bool, start: 26, end: 31, scalar: false},
	}},
	"map line": {src: "m: # note\n  k: v\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 16, keys: []string{"m"}},
		{kind: intact.Object, start: 12, end: 16, keys: []string{"k"}, line: "note"},
		{kind: intact.String, start: 15, end: 16, scalar: "v"},
	}},
	"anchored": {src: "m: &a # note\n  k: v\ncopy: *a # ref\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 28, keys: []string{"m", "copy"}},
		{kind: intact.Object, start: 3, end: 19, keys: []string{"k"}, line: "note"},
		{kind: intact.String, start: 18, end: 19, scalar: "v"},
		{kind: intact.Object, start: 26, end: 28, keys: []string{"k"}, line: "ref"},
		{kind: intact.String, start: 18, end: 19, scalar: "v", unsupported: true},
	}},
	"key alias": {src: "k: &n name\nm:\n  *n : v # c\n  o: 1\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 33, keys: []string{"k", "m"}},
		{kind: intact.String, start: 3, end: 10, scalar: "name"},
		{kind: intact.Object, start: 16, end: 33, keys: []string{"name", "o"}},
		{kind: intact.String, start: 21, end: 22, scalar: "v", line: "c"},
		{kind: intact.Integer, start: 32, end: 33, scalar: int64(1)},
	}},
	"item anchor": {src: "list:\n  - &x\n    k: 1\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 21, keys: []string{"list"}},
		{kind: intact.Array, start: 8, end: 21, length: 1},
		{kind: intact.Object, start: 10, end: 21, keys: []string{"k"}},
		{kind: intact.Integer, start: 20, end: 21, scalar: int64(1)},
	}},
	"explicit": {src: "? key\n: {k: v}\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 14, keys: []string{"key"}},
		{kind: intact.Object, start: 8, end: 14, keys: []string{"k"}},
		{kind: intact.String, start: 12, end: 13, scalar: "v"},
	}},
	"indentless": {src: "list:\n- a\n- b\nx: 1\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 18, keys: []string{"list", "x"}},
		{kind: intact.Array, start: 6, end: 13, length: 2},
		{kind: intact.String, start: 8, end: 9, scalar: "a"},
		{kind: intact.String, start: 12, end: 13, scalar: "b"},
		{kind: intact.Integer, start: 17, end: 18, scalar: int64(1)},
	}},
	"literal": {src: "s: | # note\n  text\n  # kept\nnext: 1\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 35, keys: []string{"s", "next"}},
		{kind: intact.String, start: 3, end: 28, scalar: "text\n# kept\n", line: "note"},
		{kind: intact.Integer, start: 34, end: 35, scalar: int64(1)},
	}},
	"folded": {src: "s: >-\r\n  one\r\n  two\r\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 21, keys: []string{"s"}},
		{kind: intact.String, start: 3, end: 21, scalar: "one two"},
	}},
	"unicode": {src: "ключ: 'ёж' # комментарий\r\nnext: \"\\u2603\"\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 57, keys: []string{"ключ", "next"}},
		{kind: intact.String, start: 10, end: 16, scalar: "ёж", line: "комментарий"},
		{kind: intact.String, start: 49, end: 57, scalar: "☃"},
	}},
	"root scalar": {src: "# title\nhello # line\n", nodes: []readNode{
		{kind: intact.String, start: 8, end: 13, scalar: "hello", line: "line"},
	}},
	"numbers": {src: "[+1, 0x10, 0o12, 012, -0, -0.5, 1e3, .25, 3., 1_000, yes, off, TRUE, Null, ~]", nodes: []readNode{
		{kind: intact.Array, start: 0, end: 77, length: 15},
		{kind: intact.Integer, start: 1, end: 3, scalar: int64(1)},
		{kind: intact.Integer, start: 5, end: 9, scalar: int64(16)},
		{kind: intact.Integer, start: 11, end: 15, scalar: int64(10)},
		{kind: intact.Integer, start: 17, end: 20, scalar: int64(12)},
		{kind: intact.Integer, start: 22, end: 24, scalar: int64(0)},
		{kind: intact.Float, start: 26, end: 30, scalar: float64(-0.5)},
		{kind: intact.Float, start: 32, end: 35, scalar: float64(1000)},
		{kind: intact.Float, start: 37, end: 40, scalar: float64(0.25)},
		{kind: intact.Float, start: 42, end: 44, scalar: float64(3)},
		{kind: intact.String, start: 46, end: 51, scalar: "1_000"},
		{kind: intact.String, start: 53, end: 56, scalar: "yes"},
		{kind: intact.String, start: 58, end: 61, scalar: "off"},
		{kind: intact.Bool, start: 63, end: 67, scalar: true},
		{kind: intact.Null, start: 69, end: 73},
		{kind: intact.Null, start: 75, end: 76},
	}},
	"tags": {src: "[!!str 123, !!int '010', !!bool 'true', !!float 2, !!null null, ! true]", nodes: []readNode{
		{kind: intact.Array, start: 0, end: 71, length: 6},
		{kind: intact.String, start: 1, end: 10, scalar: "123"},
		{kind: intact.Integer, start: 12, end: 23, scalar: int64(10)},
		{kind: intact.Bool, start: 25, end: 38, scalar: true},
		{kind: intact.Float, start: 40, end: 49, scalar: float64(2)},
		{kind: intact.Null, start: 51, end: 62},
		{kind: intact.String, start: 64, end: 70, scalar: "true"},
	}},
	"time": {src: "a: !!timestamp 2020-01-02 10:04:05.5 +3\nb: !!timestamp 2020-01-02\nc: 2001-01-01\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 79, keys: []string{"a", "b", "c"}},
		{kind: intact.DateTime, start: 3, end: 39, scalar: time.Date(2020, 1, 2, 10, 4, 5, 500000000, time.FixedZone("", 10800))},
		{kind: intact.DateTime, start: 43, end: 65, scalar: time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC)},
		{kind: intact.String, start: 69, end: 79, scalar: "2001-01-01"},
	}},
	"special": {src: "[.inf, -.Inf, .NaN]", nodes: []readNode{
		{kind: intact.Array, start: 0, end: 19, length: 3},
		{kind: intact.Float, start: 1, end: 5, scalar: math.Inf(1)},
		{kind: intact.Float, start: 7, end: 12, scalar: math.Inf(-1)},
		{kind: intact.Float, start: 14, end: 18, scalar: math.NaN()},
	}},
	"quoted": {src: "'0': !!str 123\nitems:\n  - value # keep\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 31, keys: []string{"0", "items"}},
		{kind: intact.String, start: 5, end: 14, scalar: "123"},
		{kind: intact.Array, start: 24, end: 31, length: 1},
		{kind: intact.String, start: 26, end: 31, scalar: "value", line: "keep"},
	}},
	"bad tag":       {src: "a: !secret text", wantErr: intact.ErrUnsupported},
	"bad date":      {src: "!!timestamp 2023-02-29", wantErr: intact.ErrUnsupported},
	"overflow":      {src: "a: 9223372036854775808", wantErr: intact.ErrUnsupported},
	"duplicate":     {src: "a: 1\n'a': 2", wantErr: intact.ErrSyntax},
	"bad syntax":    {src: "a: [1,", wantErr: intact.ErrSyntax},
	"bad key":       {src: "1: v", wantErr: intact.ErrUnsupported},
	"complex":       {src: "? [a, b]\n: x", wantErr: intact.ErrUnsupported},
	"missing alias": {src: "a: *unknown", wantErr: intact.ErrSyntax},
	"cycle":         {src: "a: &x [*x]", wantErr: intact.ErrUnsupported},
	"bad second":    {src: "---\na: 1\n---\nb: [", wantErr: intact.ErrSyntax},
	"neighbours": {src: "# a head\na: 1 # a line\n# b head\nb:\n  - x # x line\n  # y head\n  - y\n  # b foot\nc: {k: v, l: w} # c line\n", nodes: []readNode{
		{kind: intact.Object, start: 9, end: 93, keys: []string{"a", "b", "c"}},
		{kind: intact.Integer, start: 12, end: 13, scalar: int64(1), head: []string{"a head"}, line: "a line"},
		{kind: intact.Array, start: 37, end: 66, length: 2, head: []string{"b head"}, foot: []string{"b foot"}},
		{kind: intact.String, start: 39, end: 40, scalar: "x", line: "x line"},
		{kind: intact.String, start: 65, end: 66, scalar: "y", head: []string{"y head"}},
		{kind: intact.Object, start: 81, end: 93, keys: []string{"k", "l"}, line: "c line"},
		{kind: intact.String, start: 85, end: 86, scalar: "v"},
		{kind: intact.String, start: 91, end: 92, scalar: "w"},
	}},
	"mixed stream": {src: "base: &defaults\r\n  port: 80\ncopy: *defaults  # ref\r\nother: 1", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 60, keys: []string{"base", "copy", "other"}},
		{kind: intact.Object, start: 6, end: 27, keys: []string{"port"}},
		{kind: intact.Integer, start: 25, end: 27, scalar: int64(80)},
		{kind: intact.Object, start: 34, end: 43, keys: []string{"port"}, line: "ref"},
		{kind: intact.Integer, start: 25, end: 27, scalar: int64(80), unsupported: true},
		{kind: intact.Integer, start: 59, end: 60, scalar: int64(1)},
	}},
	"nested array": {src: "# h\na:\n  - x\n  - {b: 2}\n# f\n", nodes: []readNode{
		{kind: intact.Object, start: 4, end: 23, keys: []string{"a"}, foot: []string{"f"}},
		{kind: intact.Array, start: 9, end: 23, length: 2, head: []string{"h"}},
		{kind: intact.String, start: 11, end: 12, scalar: "x"},
		{kind: intact.Object, start: 17, end: 23, keys: []string{"b"}},
		{kind: intact.Integer, start: 21, end: 22, scalar: int64(2)},
	}},
	"typed key": {src: "a: !!str true\n&k name: foo\ncopy: *k\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 35, keys: []string{"a", "name", "copy"}},
		{kind: intact.String, start: 3, end: 13, scalar: "true"},
		{kind: intact.String, start: 23, end: 26, scalar: "foo"},
		{kind: intact.String, start: 33, end: 35, scalar: "name"},
	}},
	"empty collections": {src: "obj: {}\nlist: []\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 16, keys: []string{"obj", "list"}},
		{kind: intact.Object, start: 5, end: 7},
		{kind: intact.Array, start: 14, end: 16, length: 0},
	}},
	"root flow": {src: "[1, 2] # flow\n", nodes: []readNode{
		{kind: intact.Array, start: 0, end: 6, length: 2, line: "flow"},
		{kind: intact.Integer, start: 1, end: 2, scalar: int64(1)},
		{kind: intact.Integer, start: 4, end: 5, scalar: int64(2)},
	}},
	"literal end": {src: "other: |-\n  keep # text", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 23, keys: []string{"other"}},
		{kind: intact.String, start: 7, end: 23, scalar: "keep # text"},
	}},
	"negative zero": {src: "[-0.0, +0, -0, 0e10]", nodes: []readNode{
		{kind: intact.Array, start: 0, end: 20, length: 4},
		{kind: intact.Float, start: 1, end: 5, scalar: math.Copysign(0, -1)},
		{kind: intact.Integer, start: 7, end: 9, scalar: int64(0)},
		{kind: intact.Integer, start: 11, end: 13, scalar: int64(0)},
		{kind: intact.Float, start: 15, end: 19, scalar: float64(0)},
	}},
	"explicit invalid": {src: "x: !!int nope", wantErr: intact.ErrUnsupported},
	"integer bounds": {src: "[9223372036854775807, -9223372036854775808]", nodes: []readNode{
		{kind: intact.Array, start: 0, end: 43, length: 2},
		{kind: intact.Integer, start: 1, end: 20, scalar: int64(9223372036854775807)},
		{kind: intact.Integer, start: 22, end: 42, scalar: int64(-9223372036854775808)},
	}},
	"duplicate alias": {src: "k: &n name\nm:\n  name: 1\n  *n : v\n", wantErr: intact.ErrSyntax},
	"collection tag": {src: "foo: !!seq [x, y]\nbar: !!map {a: b}\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 35, keys: []string{"foo", "bar"}},
		{kind: intact.Array, start: 5, end: 17, length: 2},
		{kind: intact.String, start: 12, end: 13, scalar: "x"},
		{kind: intact.String, start: 15, end: 16, scalar: "y"},
		{kind: intact.Object, start: 23, end: 35, keys: []string{"a"}},
		{kind: intact.String, start: 33, end: 34, scalar: "b"},
	}},
	"multi header": {src: "# first\n# second\nk: a\n", nodes: []readNode{
		{kind: intact.Object, start: 17, end: 21, keys: []string{"k"}},
		{kind: intact.String, start: 20, end: 21, scalar: "a", head: []string{"first", "second"}},
	}},
	"top comments": {src: "# before\n\n# after\nx: text\n", nodes: []readNode{
		{kind: intact.Object, start: 18, end: 25, keys: []string{"x"}},
		{kind: intact.String, start: 21, end: 25, scalar: "text", head: []string{"after"}},
	}},
	"quoted key": {src: "'key #': \"# not a comment\" # tail\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 26, keys: []string{"key #"}},
		{kind: intact.String, start: 9, end: 26, scalar: "# not a comment", line: "tail"},
	}},
	"nested sequence": {src: "list:\n  - key: a # key\n    other: b\n  - key: c\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 46, keys: []string{"list"}},
		{kind: intact.Array, start: 8, end: 46, length: 2},
		{kind: intact.Object, start: 10, end: 35, keys: []string{"key", "other"}},
		{kind: intact.String, start: 15, end: 16, scalar: "a", line: "key"},
		{kind: intact.String, start: 34, end: 35, scalar: "b"},
		{kind: intact.Object, start: 40, end: 46, keys: []string{"key"}},
		{kind: intact.String, start: 45, end: 46, scalar: "c"},
	}},
	"comment gap": {src: "a: 1\n# detached\n\n# foot\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 4, keys: []string{"a"}, foot: []string{"foot"}},
		{kind: intact.Integer, start: 3, end: 4, scalar: int64(1)},
	}},
	"flow tuple": {src: "x: [a: b, c: d]\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 15, keys: []string{"x"}},
		{kind: intact.Array, start: 3, end: 15, length: 2},
		{kind: intact.Object, start: 4, end: 8, keys: []string{"a"}},
		{kind: intact.String, start: 7, end: 8, scalar: "b"},
		{kind: intact.Object, start: 10, end: 14, keys: []string{"c"}},
		{kind: intact.String, start: 13, end: 14, scalar: "d"},
	}},
	"non-ascii escapes": {src: "str: \"\\U00010348\\t\\n\"\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 21, keys: []string{"str"}},
		{kind: intact.String, start: 5, end: 21, scalar: "𐍈\t\n"},
	}},
	"zero byte": {src: "a\x00b", wantErr: intact.ErrSyntax},
	"empty root": {src: "---\n", nodes: []readNode{
		{kind: intact.Null, start: 4, end: 4},
	}},
	"root tag": {src: "!!str 1\n", nodes: []readNode{
		{kind: intact.String, start: 0, end: 7, scalar: "1"},
	}},
	"root quoted": {src: "'abc' # note\n", nodes: []readNode{
		{kind: intact.String, start: 0, end: 5, scalar: "abc", line: "note"},
	}},
	"literal header": {src: "a: |+ # head\n  hello\n\nb: 1\n", nodes: []readNode{
		{kind: intact.Object, start: 0, end: 26, keys: []string{"a", "b"}},
		{kind: intact.String, start: 3, end: 22, scalar: "hello\n\n", line: "head"},
		{kind: intact.Integer, start: 25, end: 26, scalar: int64(1)},
	}},
}
