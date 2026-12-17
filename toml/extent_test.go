package toml

import (
	"testing"

	"github.com/dgavrilov/intact/internal/core"
)

func TestExtents(t *testing.T) {
	const src = "top = 1 # t\n# head a\na = [\n  # head 0\n  1, # line 0\n  2, 3,\n] # line a\n\n" +
		"# head t\n[t] # line t\nx = 1\n[t.sub]\ny = 2\n# foot sub\n\n" +
		"[[arr]]\nz = 1\n# head arr 1\n[[arr]]\nz = 2\n[split]\nk = 1\n[other]\n[split.inner]\nd.e = 1\n"
	root, err := backend{}.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	at := func(path ...any) *core.Item {
		n := root
		for _, p := range path {
			switch k := p.(type) {
			case int:
				n = n.Children[k]
			case string:
				for i, key := range n.Keys {
					if key == k {
						n = n.Children[i]
					}
				}
			}
		}
		return n
	}
	for _, tc := range []struct {
		path []any
		want string // empty when the extent is unknown
	}{
		{[]any{"top"}, "top = 1 # t\n"},
		{[]any{"a"}, "# head a\na = [\n  # head 0\n  1, # line 0\n  2, 3,\n] # line a\n"},
		{[]any{"a", 0}, "  # head 0\n  1, # line 0\n"},
		{[]any{"a", 1}, "  2"},
		{[]any{"a", 2}, "3,\n"},
		// Replacing t by a value moves it after a, so the blank line is included.
		{[]any{"t"}, "\n# head t\n[t] # line t\nx = 1\n[t.sub]\ny = 2\n# foot sub\n"},
		{[]any{"t", "x"}, "x = 1\n"},
		{[]any{"t", "sub"}, "[t.sub]\ny = 2\n# foot sub\n"},
		{[]any{"arr"}, "[[arr]]\nz = 1\n# head arr 1\n[[arr]]\nz = 2\n"},
		{[]any{"arr", 1}, "# head arr 1\n[[arr]]\nz = 2\n"},
		{[]any{"split"}, ""},
		// Replacing inner by a value moves it after k, before [other].
		{[]any{"split", "inner"}, "[other]\n[split.inner]\nd.e = 1\n"},
		{[]any{"split", "inner", "d"}, ""},
		{[]any{"split", "inner", "d", "e"}, "d.e = 1\n"},
	} {
		n := at(tc.path...)
		got := ""
		if n.To > n.From {
			got = src[n.From:n.To]
		}
		if got != tc.want {
			t.Errorf("%v: got %q, want %q", tc.path, got, tc.want)
		}
	}
}
