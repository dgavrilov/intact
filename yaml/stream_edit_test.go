package yaml_test

import (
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
		{"k: 'old'\n...\n---\nk: untouched\n", "new", "k: 'new'\n...\n---\nk: untouched\n"},
	} {
		d := parse(t, tc.src)
		must(t, d.At("k").Set(tc.value))
		exact(t, d, tc.want)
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
