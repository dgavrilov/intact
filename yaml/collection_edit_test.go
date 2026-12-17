package yaml

import (
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

func TestCollectionEdits(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		src, want string
		edit      func(core.Node) error
	}{
		"empty mapping": {
			"{}", `{"true": [1, 2]}`,
			func(n core.Node) error { return n.At("true").Set([]int{1, 2}) },
		},
		"empty flow with comment": {
			"x: [\r\n  # keep\r\n]\n", "x: [\r\n  # keep\r\n  2\r\n]\n",
			func(n core.Node) error { return n.At("x").Append(2) },
		},
		"compact flow separators": {
			`{"a":1,"b":2,}`, `{"a":1,"b":2,"c":3,}`,
			func(n core.Node) error { return n.At("c").Set(3) },
		},
		"compact flow insert": {
			"x: [a,c,] # keep", "x: [a,b,c,] # keep",
			func(n core.Node) error { return n.At("x").Insert(1, "b") },
		},
		"delete before trailing comma": {
			"x: [a, b,] # keep", "x: [a,] # keep",
			func(n core.Node) error { return n.At("x", 1).Delete() },
		},
		"delete last after comment": {
			"x: [\n  a, # keep, too\r\n  b\n]\n", "x: [\n  a # keep, too\r\n]\n",
			func(n core.Node) error { return n.At("x", 1).Delete() },
		},
		"append after comment containing comma": {
			"x: [\n  a # keep, too\r\n]\n", "x: [\n  a, # keep, too\r\n  b\r\n]\n",
			func(n core.Node) error { return n.At("x").Append("b") },
		},
		"flow insert before head": {
			"x: [\n  # keep\r\n  b\n]\n", "x: [\n  a,\r\n  # keep\r\n  b\n]\n",
			func(n core.Node) error { return n.At("x").Insert(0, "a") },
		},
		"block insert before head": {
			"x:\n    # keep\r\n    - b\n", "x:\n    - a\r\n    # keep\r\n    - b\n",
			func(n core.Node) error { return n.At("x").Insert(0, "a") },
		},
		"append before footer and next document": {
			"x:\n  - a # keep\r\n  # tail\n---\nx: []", "x:\n  - a # keep\r\n  - b\r\n  # tail\n---\nx: []",
			func(n core.Node) error { return n.At("x").Append("b") },
		},
		"remove last indentless item": {
			"x:\r\n- a\r\ny: 2", "x:\r\n  []\r\ny: 2",
			func(n core.Node) error { return n.At("x", 0).Delete() },
		},
		"insert in compact sequence": {
			"- - b\r\n- c", "- - a\r\n  - b\r\n- c",
			func(n core.Node) error { return n.At(0).Insert(0, "a") },
		},
		"compact map under dash": {
			"- x: 1\r\n- y: 2", "- x: 1\r\n  z: 3\r\n- y: 2",
			func(n core.Node) error { return n.At(0, "z").Set(3) },
		},
		"empty flow takes the document step": {
			"a:\n    b: 1\nx: [\n]\n", "a:\n    b: 1\nx: [\n    1\n]\n",
			func(n core.Node) error { return n.At("x").Append(1) },
		},
		"block insert takes the document step": {
			"a:\n    b: 1\nx:\n- 1\n", "a:\n    b: 1\nx:\n- 1\n-\n    - 2\n",
			func(n core.Node) error { return n.At("x").Append([]int{2}) },
		},
		"nested mapping without final newline": {
			"x:\r\n    a: 1", "x:\r\n    a: 1\r\n    b:\r\n        c: 2",
			func(n core.Node) error { return n.At("x", "b").Set(map[string]int{"c": 2}) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d, err := core.Parse(backend{}, []byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			if err = tc.edit(d.At()); err != nil {
				t.Fatal(err)
			}
			got, err := d.Bytes()
			if err != nil || string(got) != tc.want {
				t.Fatalf("got %q (%v), want %q", got, err, tc.want)
			}
		})
	}
}

func TestImplicitFlowMappingCannotGrowIntoSequence(t *testing.T) {
	t.Parallel()
	d, err := core.Parse(backend{}, []byte("[a: {b: 1}, c]"))
	if err != nil {
		t.Fatal(err)
	}
	if err = d.At(0, "new").Set(2); !errors.Is(err, intact.ErrUnsupported) || d.Modified() {
		t.Fatalf("implicit mapping edit: %v, modified: %v", err, d.Modified())
	}
}
