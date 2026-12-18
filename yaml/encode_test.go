package yaml

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
)

func TestAppendYAMLStrings(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"", " ", " leading", "trailing ", "a\tb", "\ufeffstart", "a\x00b\x7f\u009f", "\ufffe\uffff",
		"a\rb\nc\u0085d\u2028e\u2029f", "---", "... end", "-", "? key", ": value", "k:",
		"# header", "a # b", "a: b", "[x]", "a,b", "{a: 1}", "!!int 4", "&a", "*a", "|", "<<",
		"TRUE", "Null", "~", ".NaN", "-.INF", "+12", "0x10", "0o77", "1e9", "1e999", "9223372036854775808",
		"don't", `a\b"c`, "ключ", "https://example.org/a#b",
	} {
		src, err := appendYAML(nil, map[string]any{text: text}, 0)
		if err != nil {
			t.Fatal(err)
		}
		root, err := readStream(src)
		if err != nil {
			t.Fatalf("%q as %q: %v", text, src, err)
		}
		if !slices.Equal(root.Keys, []string{text}) || root.Children[0].Scalar != text {
			t.Errorf("%q lost its key or string value in %q", text, src)
		}
	}
}

func TestAppendYAMLStyle(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text, want string
		style      byte
	}{
		"plain":  {"new value", "new value", 0},
		"single": {"don't", "'don''t'", '\''},
		"double": {`<a href="&">`, `"<a href=\"&\">"`, '"'},
		"fold":   {"a\nb", `"a\nb"`, '\''},
		"number": {"123", `"123"`, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src, err := appendYAML(nil, tc.text, tc.style)
			if err != nil || string(src) != tc.want {
				t.Fatalf("got %q, %v; want %q", src, err, tc.want)
			}
			if got := streamTree(t, string(src)).Scalar; got != tc.text {
				t.Fatalf("got %#v, want %q", got, tc.text)
			}
		})
	}
}

// Readers that use YAML 1.1 resolve more plain scalars than YAML 1.2 does.
func TestAppendYAMLQuotesYAML11Scalars(t *testing.T) {
	t.Parallel()
	for text, quoted := range map[string]bool{
		"yes": true, "On": true, "n": true, "=": true, "0755": true, "1_000": true, "12:30": true, "0b101": true,
		"1.2.3": true, "2024-01-02": true, "2001-12-14 21:59:43.10 -5": true, "-.5": true,
		"yesterday": false, "online": false, "8080/tcp": false, "v1.2": false, "a-b": false,
	} {
		src, err := appendYAML(nil, text, 0)
		if err != nil || (src[0] == '"') != quoted {
			t.Errorf("%q: got %s, %v; want quoted %v", text, src, err, quoted)
		}
	}
	for value, want := range map[float64]string{1e21: "1.0e+21", 1e-7: "1.0e-07", 3: "3.0", 0.5: "0.5"} {
		if got := string(appendFloat(nil, value)); got != want {
			t.Errorf("%v: got %s, want %s", value, got, want)
		}
	}
}

func TestAppendYAMLFloatIdentity(t *testing.T) {
	t.Parallel()
	for _, f := range []float64{0, math.Copysign(0, -1), 42, math.SmallestNonzeroFloat64, math.MaxFloat64,
		math.NaN(), math.Inf(1), math.Inf(-1)} {
		src, err := appendYAML([]byte("value: "), f, 0)
		if err != nil {
			t.Fatal(err)
		}
		item := streamTree(t, string(src)).Children[0]
		got, ok := item.Scalar.(float64)
		if !ok || math.Float64bits(got) != math.Float64bits(f) && !(math.IsNaN(got) && math.IsNaN(f)) {
			t.Errorf("%q: got %T %v, want float64 %v", src, item.Scalar, item.Scalar, f)
		}
	}
}

func TestAppendYAMLCollections(t *testing.T) {
	t.Parallel()
	const stamp = "!<tag:yaml.org,2002:timestamp> 2020-01-02T13:34:05.000000123+03:30"
	at := time.Date(2020, 1, 2, 13, 34, 5, 123, time.FixedZone("", 12600))
	value := map[string]any{
		"z": []any{nil, true, int64(-2), []any{}, map[string]any{}},
		"a": []any{map[string]any{"true": at}},
	}
	flow, err := appendYAML([]byte("key: "), value, 0)
	if err != nil {
		t.Fatal(err)
	}
	block, err := appendBlockYAML([]byte("key:"), value, []byte("  "), []byte("\r\n"), defaultStep)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		src  []byte
		want string
	}{
		"flow": {flow, `key: {a: [{"true": ` + stamp + `}], z: [null, true, -2, [], {}]}`},
		"block": {block, "key:\r\n  a:\r\n    -\r\n      \"true\": " + stamp +
			"\r\n  z:\r\n    - null\r\n    - true\r\n    - -2\r\n    - []\r\n    - {}"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if string(tc.src) != tc.want {
				t.Fatalf("got %q, want %q", tc.src, tc.want)
			}
			obj := streamTree(t, string(tc.src)).Children[0]
			got, ok := obj.Children[0].Children[0].Children[0].Scalar.(time.Time)
			if _, offset := got.Zone(); !ok || !got.Equal(at) || offset != 12600 {
				t.Fatalf("timestamp = %v, want %v", got, at)
			}
			list := obj.Children[1].Children
			if list[0].Kind != intact.Null || list[1].Scalar != true || list[2].Scalar != int64(-2) ||
				list[3].Kind != intact.Array || list[4].Kind != intact.Object {
				t.Fatalf("wrong scalar or empty collection type in %q", tc.src)
			}
		})
	}
}
