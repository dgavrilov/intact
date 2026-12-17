package jsonc_test

import "testing"

func TestEmptyContainerUsesDocumentIndent(t *testing.T) {
	for name, tc := range map[string]struct{ src, want string }{
		"tabs":   {"{\n\t\"b\": [\n\t]\n}", "{\n\t\"b\": [\n\t\t1\n\t]\n}"},
		"four":   {"{\n    \"b\": [\n    ]\n}", "{\n    \"b\": [\n        1\n    ]\n}"},
		"inline": {"{\"b\": [\n]}", "{\"b\": [\n  1\n]}"},
	} {
		t.Run(name, func(t *testing.T) {
			d := parse(t, tc.src)
			check(t, d, d.At("b").Append(1), tc.want)
		})
	}
}

func TestCommentKeepsUnicodePadding(t *testing.T) {
	d := parse(t, "{\"a\": 1 /*\u00a0x\u00a0*/}")
	check(t, d, d.At("a").SetLineComment("y"), "{\"a\": 1 /*\u00a0y\u00a0*/}")
}
