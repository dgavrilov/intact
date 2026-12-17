package yaml_test

import (
	"slices"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/yaml"
)

func TestStreamScalarEdits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		src, value, want string
	}{
		{"k: 'a'  # keep\r\n", "don't", "k: 'don''t'  # keep\r\n"},
		{"k: &x \"old\" # hi\n", "new", "k: &x \"new\" # hi\n"},
		{"k: !!str 'a' # keep", "1", "k: !!str '1' # keep"},
		{"k: # empty\nnext: 1\n", "ok", "k: ok # empty\nnext: 1\n"},
		{"k: |- # note\r\n  old\r\nnext: 1\r\n", "one\ntwo", "k: |- # note\r\n  one\r\n  two\r\nnext: 1\r\n"},
		{"k: >- # note\n  old\n", "text", "k: >- # note\n  text\n"},
		{"k: |-2 # keep\n    old\n", "new", "k: |-2 # keep\n  new\n"},
		{"k: |2-\n  old\n", "  new", "k: |2-\n    new\n"},
		{"k: |-\n  old\n", " new", "k: |2-\n   new\n"},
		{"k: >- # keep\r\n  old\r\n", "a\nb", "k: >- # keep\r\n  a\r\n\r\n  b\r\n"},
		{"k: |-  # note\n  old", "new\n", "k: \"new\\n\"  # note"},
		{"k: >-\n  old\n", "a\n  b\nc", "k: >-\n  a\n    b\n  c\n"},
		{"k: 'old'\n...\n---\nk: untouched\n", "new", "k: 'new'\n...\n---\nk: untouched\n"},
	} {
		d := parse(t, tc.src)
		must(t, d.At("k").Set(tc.value))
		exact(t, d, tc.want)
	}
}

func TestStreamReplacement(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		src, want string
		path      []any
		value     any
	}{
		"children": {
			"k: # keep\n  # first\n  x: 1\n  y: 2 # last\n  # tail\nz: 0\n",
			"k: # keep\n  new: 3\n  # tail\nz: 0\n", []any{"k"}, map[string]int{"new": 3},
		},
		"scalar": {
			"k:\r\n  - old # gone\r\nz: 0\r\n", "k:\r\n  new\r\nz: 0\r\n", []any{"k"}, "new",
		},
		"local step": {
			"text: |\n      x\nk:\n    x: 1\n",
			"text: |\n      x\nk:\n    x: 1\n    a:\n        b:\n            - 1\n",
			[]any{"k", "a"}, map[string]any{"b": []int{1}},
		},
		"replace nested": {
			"k:\n    x: 1\n", "k:\n    a:\n        - 1\n", []any{"k"}, map[string]any{"a": []int{1}},
		},
		"explicit end":   {"---\n...\n", "---\nnew\n...\n", nil, "new"},
		"next document":  {"---\r\n---\r\nx: 1", "---\r\nnew\r\n---\r\nx: 1", nil, "new"},
		"marker only":    {"---", "--- new", nil, "new"},
		"sequence digit": {"- |\n  old\n", "- |2-\n   x\n", []any{0}, " x"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := parse(t, tc.src)
			must(t, d.At(tc.path...).Set(tc.value))
			exact(t, d, tc.want)
		})
	}
}

// A comment in an empty document is its foot and stays one after a write.
// A stream without a document keeps its comments as a header.
func TestEmptyDocumentFoot(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		src, want string
		foot      []string
	}{
		{"---\n# c\n...\n", "---\nnew\n# c\n...\n", []string{"c"}},
		{"---\n# a\n\n# b\n", "---\n# a\n\nnew\n# b\n", []string{"b"}},
		{"---\r\n# c\r\n---\r\nx: 1", "---\r\nnew\r\n# c\r\n---\r\nx: 1", []string{"c"}},
		{"# c\n", "# c\n---\nnew\n", nil},
	} {
		d := parse(t, tc.src)
		must(t, d.At().Set("new"))
		exact(t, d, tc.want)
		got, err := d.At().Comments()
		must(t, err)
		if !slices.Equal(got.Foot, tc.foot) {
			t.Errorf("%q: got foot %q, want %q", tc.src, got.Foot, tc.foot)
		}
	}
}

func TestStreamEditRollback(t *testing.T) {
	t.Parallel()
	const src = "name: before\nbase: &a {key: 1}\ncopy: *a\n"
	d := parse(t, src)
	err := d.Edit(func(root yaml.Node) error {
		if setErr := root.At("name").Set("after"); setErr != nil {
			return setErr
		}
		return root.At("copy", "key").Set(2)
	})
	unsupported(t, d, src, err)
	must(t, d.At("name").SetComments(intact.Comments{Head: []string{"first"}, Line: "line"}))
	exact(t, d, "# first\nname: before # line\nbase: &a {key: 1}\ncopy: *a\n")
}
