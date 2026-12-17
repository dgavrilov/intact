package yaml

import (
	"testing"

	"github.com/dgavrilov/intact/internal/core"
)

// An entry extent must cover every comment that the entry or its children
// own, even when a child comment lies past the value of the entry.
func TestEntryExtents(t *testing.T) {
	t.Parallel()
	const src = "# head\na: 1 # line\nlist:\r\n  - one\r\n  - two # note\r\n" +
		"flow: [\n  1, # c\n  2\n  ]\n? key\n: {k: v}\n"
	root, err := backend{}.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	text := func(x *core.Item) string {
		if x.To <= x.From {
			return "unknown"
		}
		return src[x.From:x.To]
	}
	list, flow := root.Children[1], root.Children[2]
	for _, c := range []struct {
		x    *core.Item
		want string
	}{
		{root.Children[0], "# head\na: 1 # line\n"},
		{list, "list:\r\n  - one\r\n  - two # note\r\n"},
		{list.Children[1], "  - two # note\r\n"},
		{flow.Children[0], "  1, # c\n"},
		{flow.Children[1], "  2\n"},
		{root.Children[3], "? key\n: {k: v}\n"},
		{root.Children[3].Children[0], "k: v"},
	} {
		if got := text(c.x); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
