package jsonc_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc"
)

func TestUnicodeEscapes(t *testing.T) {
	t.Parallel()
	for _, src := range []string{`"\ud800"`, `"\uDFFF"`, `"\ud800\u0041"`, `{"\uD800":1}`, `"\uD800\\uDC00"`} {
		for _, strict := range []bool{false, true} {
			p := jsonc.Parse
			if strict {
				p = jsonc.ParseStrict
			}
			if _, err := p([]byte(src)); !errors.Is(err, intact.ErrSyntax) {
				t.Errorf("strict=%v: %s: %v", strict, src, err)
			}
		}
	}
	d := parse(t, `{"\ud834\udd1e":"\\uD800"}`)
	check(t, d, d.At("\U0001D11E").Set(`\uD800`), `{"\ud834\udd1e":"\\uD800"}`)
}

// Small and wide objects read the last occurrence of a repeated key.
func TestRepeatedKeys(t *testing.T) {
	t.Parallel()
	for _, n := range []int{3, 40} {
		var b strings.Builder
		b.WriteString("{")
		for i := range n {
			fmt.Fprintf(&b, "%q:%d,", fmt.Sprint("k", i), i)
		}
		b.WriteString(`"k1":-1}`)
		d := parse(t, b.String())
		v, err := d.At("k1").AsInt()
		count, lenErr := d.At().Len()
		if err != nil || lenErr != nil || v != -1 || count != n {
			t.Errorf("%d keys: got k1=%d, %d keys, %v, %v", n, v, count, err, lenErr)
		}
	}
}

func TestInvalidNumber(t *testing.T) {
	t.Parallel()
	for _, src := range []string{"01", "+1", "1.", ".5", "-", "1e"} {
		if _, err := jsonc.Parse([]byte(src)); err == nil || !strings.HasSuffix(err.Error(), "invalid number") {
			t.Errorf("%s: got %v", src, err)
		}
	}
	if _, err := jsonc.Parse([]byte("nul")); err == nil || !strings.HasSuffix(err.Error(), "invalid JSON literal") {
		t.Errorf("nul: got %v", err)
	}
}

func TestPositions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ src, want string }{
		{"{\r\n\"я\": ?}", "line 2, column 6"},
		{`["private\q"]`, "line 1, column 11"},
		{`[0,1e+]`, "line 1, column 4"},
	} {
		_, err := jsonc.Parse([]byte(tc.src))
		if !errors.Is(err, intact.ErrSyntax) || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private") {
			t.Errorf("%s: want %s, got %v", tc.src, tc.want, err)
		}
	}
}

func TestDepthBoundary(t *testing.T) {
	t.Parallel()
	for _, prefix := range []string{"[", `{"a":`} {
		end := "]"
		if prefix != "[" {
			end = "}"
		}
		src := strings.Repeat(prefix, 256) + "0" + strings.Repeat(end, 256)
		d := parse(t, src)
		v, err := d.At().Value()
		if err != nil {
			t.Fatal(err)
		}
		check(t, d, d.At().Set(v), src)
		if _, err := jsonc.ParseStrict([]byte(prefix + src + end)); !errors.Is(err, intact.ErrUnsupported) {
			t.Fatalf("depth 257: %v", err)
		}
	}
}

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
	if v, err := parse(t, `[{"a":1,"\u0061":2}]`).At(0, "a").AsInt(); err != nil || v != 2 {
		t.Fatal(v, err)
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
