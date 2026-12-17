package yaml_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/yaml"
)

func TestEntryComments(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		src  string
		path []any
		want intact.Comments
	}{
		"root":             {"# top\nkey: 1 # line\n# foot\n", nil, intact.Comments{Foot: []string{"foot"}}},
		"root directives":  {"%YAML 1.2\n--- # doc\nk: v\n", nil, intact.Comments{}},
		"mapping entry":    {"a:\n  # h\n  b: 2 # l\n", []any{"a", "b"}, intact.Comments{Head: []string{"h"}, Line: "l"}},
		"block item":       {"list:\n  # h\n  - x # l\n  - y\n", []any{"list", 0}, intact.Comments{Head: []string{"h"}, Line: "l"}},
		"root block item":  {"# head\n- a\n", []any{0}, intact.Comments{Head: []string{"head"}}},
		"dash comment":     {"list:\n  - # dash\n    value\n", []any{"list", 0}, intact.Comments{Line: "dash"}},
		"dash mapping":     {"list:\n  - # dash\n    k: v # kv\n", []any{"list", 0}, intact.Comments{Line: "dash"}},
		"flow inline":      {"list: [\n  a, # first\n  b\n  ]\n", []any{"list", 0}, intact.Comments{Line: "first"}},
		"flow without":     {"list: [\n  a, # first\n  b\n  ]\n", []any{"list", 1}, intact.Comments{}},
		"flow head":        {"list: [\n  # h\n  a,\n  b # second\n  ]\n", []any{"list", 0}, intact.Comments{Head: []string{"h"}}},
		"flow last":        {"list: [\n  # h\n  a,\n  b # second\n  ]\n", []any{"list", 1}, intact.Comments{Line: "second"}},
		"flow on one line": {"list: [a, b] # l\n", []any{"list", 1}, intact.Comments{}},
		"anchored mapping": {"list:\n  - &x\n    k: 1\n", []any{"list", 0}, intact.Comments{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := parse(t, tc.src).At(tc.path...).Comments()
			must(t, err)
			if !slices.Equal(got.Head, tc.want.Head) || got.Line != tc.want.Line || !slices.Equal(got.Foot, tc.want.Foot) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
	d := parse(t, "list:\n  - # dash\n    value # v\n")
	if _, err := d.At("list", 0).Comments(); !errors.Is(err, intact.ErrUnsupported) {
		t.Fatalf("two inline comments returned %v", err)
	}
}

func TestEditLineComment(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		src, line, want string
		path            []any
	}{
		"add":              {"a: 1\n", "new", "a: 1 # new\n", []any{"a"}},
		"replace":          {"a: 1  #  old\n", "new", "a: 1  #  new\n", []any{"a"}},
		"clear":            {"a: 1  #  old\n", "", "a: 1\n", []any{"a"}},
		"clear before key": {"a: 1 #old\nb: 2\n", "", "a: 1\nb: 2\n", []any{"a"}},
		"block mapping":    {"m:\n  k: v\n", "x", "m: # x\n  k: v\n", []any{"m"}},
		"anchored mapping": {"m: &a\n  k: v\n", "x", "m: &a # x\n  k: v\n", []any{"m"}},
		"literal":          {"s: |\n  text\n", "x", "s: | # x\n  text\n", []any{"s"}},
		"dash replace":     {"list:\n  - # dash\n    value\n", "nv", "list:\n  - # nv\n    value\n", []any{"list", 0}},
		"dash mapping":     {"list:\n  - # dash\n    k: v\n", "nv", "list:\n  - # nv\n    k: v\n", []any{"list", 0}},
		"flow replace":     {"list: [\n  a, # first\n  b\n  ]\n", "nv", "list: [\n  a, # nv\n  b\n  ]\n", []any{"list", 0}},
		"flow clear":       {"list: [\n  a, # first\n  b\n  ]\n", "", "list: [\n  a,\n  b\n  ]\n", []any{"list", 0}},
		"item add":         {"- a # one\n- b\n", "two", "- a # one\n- b # two\n", []any{1}},
		"item clear":       {"- a # one\n- b\n", "", "- a\n- b\n", []any{0}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := parse(t, tc.src)
			must(t, d.At(tc.path...).SetLineComment(tc.line))
			exact(t, d, tc.want)
		})
	}
}

func TestUnsupportedCommentEdits(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		src  string
		path []any
		edit func(yaml.Node) error
	}{
		"root line":       {"a: 1 # c\n", nil, func(n yaml.Node) error { return n.SetLineComment("x") }},
		"two inline":      {"list:\n  - # dash\n    value # v\n", []any{"list", 0}, func(n yaml.Node) error { return n.SetLineComment("") }},
		"flow one line":   {"list: [a, b]\n", []any{"list", 1}, func(n yaml.Node) error { return n.SetLineComment("x") }},
		"root head":       {"a: 1\n", nil, func(n yaml.Node) error { return n.SetHeadComment("h") }},
		"flow entry head": {"a: {b: 1}\n", []any{"a", "b"}, func(n yaml.Node) error { return n.SetHeadComment("h") }},
		"flow foot":       {"a: [1]\n", []any{"a"}, func(n yaml.Node) error { return n.SetFootComment("f") }},
		"scalar foot":     {"a: 1\n", []any{"a"}, func(n yaml.Node) error { return n.SetFootComment("f") }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := parse(t, tc.src)
			if err := tc.edit(d.At(tc.path...)); !errors.Is(err, intact.ErrUnsupported) {
				t.Fatalf("got %v", err)
			}
			exact(t, d, tc.src)
		})
	}
}

func TestAnchoredFootComment(t *testing.T) {
	t.Parallel()
	d := parse(t, "m: &x\n  k: v\nn: 1\n")
	must(t, d.At("m").SetFootComment("f"))
	exact(t, d, "m: &x\n  k: v\n  # f\nn: 1\n")
}
