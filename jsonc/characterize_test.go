package jsonc_test

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/dgavrilov/intact"
)

func TestSetValueEncoding(t *testing.T) {
	for _, tc := range []struct {
		value     any
		set, ins  string
		wantError error
	}{
		{value: nil, set: `{"x": null}`, ins: `[null,0]`},
		{value: true, set: `{"x": true}`, ins: `[true,0]`},
		{value: false, set: `{"x": false}`, ins: `[false,0]`},
		{value: int64(-7), set: `{"x": -7}`, ins: `[-7,0]`},
		{value: 3, set: `{"x": 3}`, ins: `[3,0]`},
		{value: 1.0, set: `{"x": 1.0}`, ins: `[1.0,0]`},
		{value: 2.5, set: `{"x": 2.5}`, ins: `[2.5,0]`},
		{value: 1e21, set: `{"x": 1e+21}`, ins: `[1e+21,0]`},
		{value: 1e-7, set: `{"x": 1e-07}`, ins: `[1e-07,0]`},
		{
			value: "q\"\\\n\t\x01<>&\u00e9\U0001F600\u2028",
			set:   "{\"x\": \"q\\\"\\\\\\n\\t\\u0001<>&\u00e9\U0001F600\u2028\"}",
			ins:   "[\"q\\\"\\\\\\n\\t\\u0001<>&\u00e9\U0001F600\u2028\",0]",
		},
		{value: json.Number("1e400"), set: `{"x": 1e400}`, ins: `[1e400,0]`},
		{value: json.Number("12"), set: `{"x": 12}`, ins: `[12,0]`},
		{value: json.Number("1.5"), set: `{"x": 1.5}`, ins: `[1.5,0]`},
		{value: []any{}, set: `{"x": []}`, ins: `[[],0]`},
		{value: []any{nil, 1, []any{"a"}}, set: `{"x": [null,1,["a"]]}`, ins: `[[null,1,["a"]],0]`},
		{value: map[string]any{}, set: `{"x": {}}`, ins: `[{},0]`},
		{
			value: map[string]any{"b": 1, "a": []any{2.0}, "c": map[string]any{"z": nil, "y": false}},
			set:   `{"x": {"a":[2.0],"b":1,"c":{"y":false,"z":null}}}`,
			ins:   `[{"a":[2.0],"b":1,"c":{"y":false,"z":null}},0]`,
		},
		{value: math.NaN(), wantError: intact.ErrUnsupported},
		{value: math.Inf(1), wantError: intact.ErrUnsupported},
		{value: math.Inf(-1), wantError: intact.ErrUnsupported},
		{value: map[string]any{"a": math.NaN()}, wantError: intact.ErrUnsupported},
		{value: json.Number(""), wantError: intact.ErrTypeMismatch},
		{value: json.Number("x"), wantError: intact.ErrTypeMismatch},
		{value: struct{}{}, wantError: intact.ErrUnsupported},
		{value: []any{1, struct{}{}}, wantError: intact.ErrUnsupported},
		{value: map[string]any{"a": struct{}{}}, wantError: intact.ErrUnsupported},
	} {
		d := parse(t, `{"x": 0}`)
		a := parse(t, `[0]`)
		setErr, insErr := d.At("x").Set(tc.value), a.At().Insert(0, tc.value)
		if tc.wantError != nil {
			if !errors.Is(setErr, tc.wantError) || !errors.Is(insErr, tc.wantError) {
				t.Fatalf("%#v: got %v, %v, want %v", tc.value, setErr, insErr, tc.wantError)
			}
			check(t, d, nil, `{"x": 0}`)
			check(t, a, nil, `[0]`)
			continue
		}
		check(t, d, setErr, tc.set)
		check(t, a, insErr, tc.ins)
	}
}

func TestSetCommentsCharacterization(t *testing.T) {
	type C = intact.Comments
	const obj = "{\n  \"a\": 1,\n  \"b\": 2\n}"
	for _, tc := range []struct {
		src  string
		path []any
		c    C
		want string // empty means ErrUnsupported and unchanged source
	}{
		{obj, []any{"b"}, C{Head: []string{"h"}, Line: "l", Foot: []string{"f"}}, ""},
		{obj, []any{"a"}, C{Foot: []string{"f"}}, ""},
		{"{\n  \"a\": 1\n  // f\n  ,\n  \"b\": 2\n}", []any{"a"}, C{Foot: []string{"f", "g"}}, "{\n  \"a\": 1\n  // f\n  // g\n  ,\n  \"b\": 2\n}"},
		{obj, []any{"a"}, C{Line: "l", Foot: []string{"f"}}, ""},
		{"{\n  \"a\": 1 /* x */,\n  \"b\": 2\n}", []any{"a"}, C{Line: "y"}, "{\n  \"a\": 1 /* y */,\n  \"b\": 2\n}"},
		{"{\n  \"a\": 1, // x\n  \"b\": 2\n}", []any{"a"}, C{Line: "y"}, "{\n  \"a\": 1, // y\n  \"b\": 2\n}"},
		{"{\n  \"a\": 1, // x\n  \"b\": 2\n}", []any{"a"}, C{Line: "a*/b"}, "{\n  \"a\": 1, // a*/b\n  \"b\": 2\n}"},
		{"{\n  \"a\": 1, /* x */\n  \"b\": 2\n}", []any{"a"}, C{Line: "a*/b"}, ""},
		{`{"a": 1, "b": 2}`, []any{"a"}, C{Line: "l"}, `{"a": 1 /* l */, "b": 2}`},
		{`{"a": 1, "b": 2}`, []any{"a"}, C{Line: "a*/b"}, ""},
		{`{"a": 1, "b": 2}`, []any{"b"}, C{Head: []string{"h"}}, "{\"a\": 1,\n// h\n\"b\": 2}"},
		{`{"a": 1, "b": 2}`, []any{"b"}, C{Line: "l"}, `{"a": 1, "b": 2 /* l */}`},
		{"{\n  // h1\n  // h2\n  \"a\": 1 // l\n  // f1\n}", []any{"a"}, C{Head: []string{"h1"}}, "{\n  // h1\n  \"a\": 1\n  // f1\n}"},
		{"{\n  // h1\n  // h2\n  \"a\": 1 // l\n}", []any{"a"}, C{Head: []string{"x", "h2", "h3"}, Line: "l"}, "{\n  // x\n  // h2\n  // h3\n  \"a\": 1 // l\n}"},
		{"{\n  /* h1 */\n  \"a\": 1\n}", []any{"a"}, C{Head: []string{"a */ b"}}, ""},
		{"{\n  /* h1 */ \"a\": 1\n}", []any{"a"}, C{}, "{\n  \"a\": 1\n}"},
		{"[\n  1,\n  2\n]", []any{0}, C{Head: []string{"h"}, Line: "l"}, "[\n  // h\n  1, // l\n  2\n]"},
		{"[\n  1,\n  2\n]", []any{1}, C{Head: []string{"h"}, Line: "l", Foot: []string{"f"}}, ""},
		{"[1, 2]", []any{1}, C{Head: []string{"h"}}, "[1,\n// h\n2]"},
		{"[1,\t 2]", []any{1}, C{Head: []string{"h"}}, "[1,\n// h\n2]"},
		{"[1, 2]", []any{0}, C{Foot: []string{"f"}}, ""},
		{"[1 /* f */, 2]", []any{0}, C{Foot: []string{"g", "h"}}, ""},
		{"[\n  1, // l\n  2\n]", []any{0}, C{Line: "l", Foot: []string{"f"}}, ""},
		{`{"a": [1, 2]}`, []any{"a"}, C{Foot: []string{"f"}}, "{\"a\": [1, 2\n// f\n]}"},
		{"{\n  \"a\": [\n    1\n  ]\n}", []any{"a"}, C{Foot: []string{"f"}}, "{\n  \"a\": [\n    1\n    // f\n  ]\n}"},
		{"{\n  \"a\": []\n}", []any{"a"}, C{Foot: []string{"f"}}, "{\n  \"a\": [\n    // f\n  ]\n}"},
		{"{\n  \"a\": {} // f\n}", []any{"a"}, C{Foot: []string{"f", "g"}}, "{\n  \"a\": {\n    // f\n    // g\n  }\n}"},
		{"{\n  \"a\": 1\n} // l\n// f\n", nil, C{Head: []string{"h"}, Line: "m", Foot: []string{"g", "z"}}, "// h\n{\n  \"a\": 1\n} // m\n// g\n// z\n"},
		{`{"a": 1}`, nil, C{Head: []string{"h"}, Line: "l", Foot: []string{"f"}}, "// h\n{\"a\": 1} /* l */\n// f"},
		{"{\"a\": 1}\n", nil, C{Foot: []string{"f"}}, "{\"a\": 1}\n// f\n"},
		{"{\r\n  \"a\": 1\r\n} // l\r\n", nil, C{Line: "l", Foot: []string{"f"}}, "{\r\n  \"a\": 1\r\n} // l\r\n// f\r\n"},
		{"[1]", nil, C{Foot: []string{"f"}}, "[1]\n// f"},
		{"// h\n{\"a\": 1} // l\n// f", nil, C{}, `{"a": 1}`},
		{"1", nil, C{Foot: []string{"f"}}, "1\n// f"},
		{"1 // l", nil, C{Foot: []string{"f"}}, "1\n// f"},
		{"{\n  \"a\": 1 // l\n  // f\n}", []any{"a"}, C{Foot: []string{"g", "h"}}, ""},
		{"{\"a\": 1\n  // f\n}", nil, C{}, "{\"a\": 1\n}"},
		{"{\"a\": 1 /* f */ /* g */}", nil, C{Foot: []string{"F"}}, "{\"a\": 1 /* f */ /* F */}"},
		{"[1, /* a */ /* b */ 2]", []any{1}, C{Head: []string{"b"}}, "[1, /* a */ /* b */\n// b\n2]"},
		{"[1, /* a */ /* b */ 2]", []any{0}, C{Foot: []string{"x"}}, ""},
		{"{\"a\": 1 /* f */ /* g */ }", nil, C{}, "{\"a\": 1 /* f */ }"},
		{"{\"a\": 1, /* g */ }", nil, C{Head: []string{"h"}}, "// h\n{\"a\": 1, /* g */ }"},
	} {
		d := parse(t, tc.src)
		err := d.At(tc.path...).SetComments(tc.c)
		if tc.want == "" {
			if !errors.Is(err, intact.ErrUnsupported) {
				t.Fatalf("%q %v: got %v, want ErrUnsupported", tc.src, tc.path, err)
			}
			check(t, d, nil, tc.src)
			continue
		}
		check(t, d, err, tc.want)
		got, err := d.At(tc.path...).Comments()
		if err != nil || !commentsEqual(got, tc.c) {
			t.Fatalf("%q %v: read back %#v (%v), want %#v", tc.src, tc.path, got, err, tc.c)
		}
	}
}

func commentsEqual(a, b intact.Comments) bool {
	return a.Line == b.Line && slices.Equal(a.Head, b.Head) && slices.Equal(a.Foot, b.Foot)
}
