package jsonc_test

import (
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc"
)

func TestCommentAtEOF(t *testing.T) {
	t.Parallel()
	const src = "{\"a\": [1 /* , */, 2,],} // конец"
	d := parse(t, src)
	check(t, d, d.At("a", 1).Set(3), "{\"a\": [1 /* , */, 3,],} // конец")
	for _, input := range []string{"1 //", "1 // конец", `{"a":[1,]}`, `[{"a":1,}]`, `{"a" /* c */:1}`} {
		if _, err := jsonc.ParseStrict([]byte(input)); !errors.Is(err, intact.ErrSyntax) {
			t.Errorf("strict %q: %v", input, err)
		}
	}
	for _, input := range []string{"1 /* //", "[1 // ]", "1 //\u2028", "1 //\u2029", `{"a":1,,}`} {
		if _, err := jsonc.Parse([]byte(input)); !errors.Is(err, intact.ErrSyntax) {
			t.Errorf("invalid %q: %v", input, err)
		}
	}
}

func TestStrictAndDuplicates(t *testing.T) {
	for _, src := range []string{`{"x": [1,]}`, `/*x*/ {}`, `{"x": 1,}`} {
		parse(t, src)
		if _, err := jsonc.ParseStrict([]byte(src)); !errors.Is(err, intact.ErrSyntax) {
			t.Fatalf("strict parse of %s: %v", src, err)
		}
	}
	if _, err := jsonc.Parse([]byte(`[{"a":1,"\u0061":2}]`)); !errors.Is(err, intact.ErrSyntax) {
		t.Fatal(err)
	}
	d, err := jsonc.ParseStrict([]byte(`[1]`))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.At(0).SetLineComment("no"); !errors.Is(err, intact.ErrUnsupported) {
		t.Fatal(err)
	}
	check(t, d, d.At().Append(false), `[1,false]`)
}
