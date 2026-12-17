package jsonc_test

import (
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc"
)

// Edits of one entry stay inside its extent or the gap next to it, so the
// neighbours keep their values and comments.
func TestEntryEditsKeepNeighbours(t *testing.T) {
	const src = "{\n  // ha\n  \"a\": 1, // la\n  // hb\n  \"b\": [\n    // h0\n    1, // l0\n    2 /* l1 */\n  ], // lb\n  \"c\": {\"x\": 1} /* lc */\n}\n"
	for _, tc := range []struct {
		name string
		edit func(*jsonc.Document) error
		want string
	}{
		{"set", func(d *jsonc.Document) error { return d.At("b", 0).Set(7) },
			"{\n  // ha\n  \"a\": 1, // la\n  // hb\n  \"b\": [\n    // h0\n    7, // l0\n    2 /* l1 */\n  ], // lb\n  \"c\": {\"x\": 1} /* lc */\n}\n"},
		{"delete element", func(d *jsonc.Document) error { return d.At("b", 0).Delete() },
			"{\n  // ha\n  \"a\": 1, // la\n  // hb\n  \"b\": [\n    2 /* l1 */\n  ], // lb\n  \"c\": {\"x\": 1} /* lc */\n}\n"},
		{"insert", func(d *jsonc.Document) error { return d.At("b").Insert(1, 9) },
			"{\n  // ha\n  \"a\": 1, // la\n  // hb\n  \"b\": [\n    // h0\n    1, // l0\n    9,\n    2 /* l1 */\n  ], // lb\n  \"c\": {\"x\": 1} /* lc */\n}\n"},
		{"delete member", func(d *jsonc.Document) error { return d.At("a").Delete() },
			"{\n  // hb\n  \"b\": [\n    // h0\n    1, // l0\n    2 /* l1 */\n  ], // lb\n  \"c\": {\"x\": 1} /* lc */\n}\n"},
		{"head", func(d *jsonc.Document) error { return d.At("b", 1).SetHeadComment("H1") },
			"{\n  // ha\n  \"a\": 1, // la\n  // hb\n  \"b\": [\n    // h0\n    1, // l0\n    // H1\n    2 /* l1 */\n  ], // lb\n  \"c\": {\"x\": 1} /* lc */\n}\n"},
		{"line after comma", func(d *jsonc.Document) error { return d.At("a").SetLineComment("LA") },
			"{\n  // ha\n  \"a\": 1, // LA\n  // hb\n  \"b\": [\n    // h0\n    1, // l0\n    2 /* l1 */\n  ], // lb\n  \"c\": {\"x\": 1} /* lc */\n}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := parse(t, src)
			check(t, d, tc.edit(d), tc.want)
			for key, line := range map[string]string{"b": "lb", "c": "lc"} {
				wantLine(t, d.At(key), line)
			}
			if raw, err := d.At("c").Raw(); err != nil || string(raw) != `{"x": 1}` {
				t.Fatalf("raw c: %q %v", raw, err)
			}
		})
	}
}

// A one-line object loses an entry together with the blank after its comma,
// and a head comment on a same-line entry moves it to its own line.
func TestSameLineEntries(t *testing.T) {
	d := parse(t, `{"a": 1, "b": 2, "c": 3}`)
	check(t, d, d.At("a").Delete(), `{"b": 2, "c": 3}`)
	check(t, d, d.At("c").SetComments(intact.Comments{Head: []string{"h"}}), "{\"b\": 2,\n// h\n\"c\": 3}")
	check(t, d, d.At("b").Delete(), "{\n// h\n\"c\": 3}")
}
