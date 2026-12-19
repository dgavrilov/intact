package intact_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
	"github.com/dgavrilov/intact/jsonc"
	"github.com/dgavrilov/intact/toml"
	"github.com/dgavrilov/intact/yaml"
)

// paths lists up to limit paths in source order, the root first.
func paths[N node[N]](n N, path []any, limit int, out [][]any) [][]any {
	if len(out) >= limit {
		return out
	}
	out = append(out, path)
	for key, child := range n.Members() {
		out = paths(child, append(slices.Clip(path), key), limit, out)
	}
	for i, child := range n.Elements() {
		out = paths(child, append(slices.Clip(path), i), limit, out)
	}
	return out
}

// fuzzDocument checks the invariants every editor keeps for any input:
// parsing does not panic, unedited bytes are the input, setting a value to
// itself changes nothing, and a failed edit leaves the bytes as they were.
func fuzzDocument[D document[N], N node[N]](t *testing.T, parse parser[D], src []byte) {
	t.Helper()
	d, err := parse(src)
	if err != nil {
		return
	}
	if out, _ := d.Bytes(); !bytes.Equal(out, src) {
		t.Fatalf("round trip changed bytes: %q", out)
	}
	for _, path := range paths(d.At(), nil, 32, nil) {
		n := d.At(path...)
		v, err := n.Value()
		if err != nil {
			t.Fatalf("value %v: %v", path, err)
		}
		// The value of a repeated key loses its earlier occurrences, so it
		// cannot be set back.
		err = n.Set(v)
		repeated := errors.Is(err, intact.ErrUnsupported) && strings.Contains(err.Error(), "repeated")
		if err != nil && !repeated {
			t.Fatalf("set %v to itself: %v", path, err)
		}
		if out, _ := d.Bytes(); !bytes.Equal(out, src) {
			t.Fatalf("set %v to itself changed bytes: %q", path, out)
		}
		if len(path) == 0 {
			continue
		}
		edited, err := parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if err = edited.At(path...).Set("fuzz"); err != nil {
			if out, _ := edited.Bytes(); !bytes.Equal(out, src) || edited.Modified() {
				t.Fatalf("failed set %v changed bytes: %q", path, out)
			}
			continue
		}
		out, _ := edited.Bytes()
		back, err := parse(out)
		if err != nil {
			t.Fatalf("set %v produced unparsable %q: %v", path, out, err)
		}
		if got, err := back.At(path...).AsString(); err != nil || got != "fuzz" {
			t.Fatalf("set %v reads back %q, %v from %q", path, got, err, out)
		}
	}
}

func FuzzINI(f *testing.F) {
	for _, s := range []string{"", "x=1\n", "; c\n[a]\nb = 'q' ; l\nc: 2\n\n; d\n", "[a]\r\nx=1\r\n[b]\r\n"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) { fuzzDocument(t, ini.Parse, src) })
}

func FuzzJSONC(f *testing.F) {
	for _, s := range []string{"{}", `{"a": [1, 2.5, "s", null, true]}`, "{\n  // c\n  \"a\": {\"b\": 1}, /* x */\n}\n", "[ /* h */ 1, 2 ]"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) { fuzzDocument(t, jsonc.Parse, src) })
}

func FuzzTOML(f *testing.F) {
	for _, s := range []string{
		"", "a = 1 # c\n", "[t]\nx = [1, 2] # l\n[[r]]\ny = 'q'\n",
		"a.b = 01:02:03.5\nd = 2026-01-02T03:04:05+05:30\n",
		"[[a]]\n[a.b]\nx=1\n[[a]]\n[a.b]\nx=2\n", "a=[{b.c=1,b.d=2},{b=3}]",
		"a.b=1\n[a]\n", "x = [0xff, 1_000.0, -inf, nan, 12:34, 2000-02-29]",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) { fuzzDocument(t, toml.Parse, src) })
}

func FuzzYAML(f *testing.F) {
	for _, s := range []string{
		"", "a: 1 # c\n", "# h\na:\n  - x\n  - {b: 2}\n# f\n", "t: 2026-01-02T03:04:05+03:00\n---\nb: 1\n",
		"---\r\n---\nключ: 𐐀 # текст\r\n", "a: &x #\n  # между\r\n  b: 1\nc: *x\n",
		"a: [1, # один\r\n  2] #\n", "a: |-2 # текст\r\n    old\r\n", "a: >-\n  x\n\n  y\n",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) { fuzzDocument(t, yaml.Parse, src) })
}
