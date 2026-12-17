package toml_test

import (
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/toml"
)

func parse(t *testing.T, src string) *toml.Document {
	t.Helper()
	d, err := toml.Parse([]byte(src))
	must(t, err)
	return d
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func exact(t *testing.T, d *toml.Document, want string) {
	t.Helper()
	out, err := d.Bytes()
	must(t, err)
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	parse(t, string(out))
}

func TestRejections(t *testing.T) {
	for _, src := range []string{"x=1\nx=2", "[a]\n[a]", "a=[1", "d=2024-02-31"} {
		if _, err := toml.Parse([]byte(src)); !errors.Is(err, intact.ErrSyntax) {
			t.Fatal(src, err)
		}
	}
	const src = "x=[1, 2]"
	d := parse(t, src)
	for _, err := range []error{d.At("x").Set(nil), d.At("x", 0).SetLineComment("hides next item")} {
		if !errors.Is(err, intact.ErrUnsupported) {
			t.Fatal(err)
		}
	}
	exact(t, d, src)
}
