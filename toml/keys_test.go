package toml_test

import (
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/toml"
)

func TestConflictingDefinitions(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		"a.b = 1\n[a]", "a = {}\n[a.b]", "a = []\n[[a]]", "[[a]]\n[a]", "[a]\n[[a]]",
		"a = 1\na.b = 2", "a.b = 1\na = 2", "[a.b]\n[a]\nb.c = 1", "[a.b]\n[a]\n[a]",
		`a = [{x = 1, "\u0078" = 2}]`, `a = {b = {c = 1}, b.d = 2}`,
		"[[a]]\n[a.b]\n[a.b]", "[[a]]\nx = 1\n[[a.x]]",
	} {
		if _, err := toml.Parse([]byte(src)); !errors.Is(err, intact.ErrSyntax) {
			t.Errorf("%q: want syntax error, got %v", src, err)
		}
	}
}

func TestTableScopes(t *testing.T) {
	t.Parallel()
	const first = "[a.b]\nx = 1\n[a]\nc.d = 2\n[a.c.e]\nf = 3\n[[r]]\n[r.s]\nx = 1\n"
	const second = "[[r]]\n[r.s]\nx = 2 # last\n"
	d := parse(t, first+second)
	must(t, d.At("r", 1, "s", "x").Set(4))
	exact(t, d, first+"[[r]]\n[r.s]\nx = 4 # last\n")
}
