package jsonc_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
)

func TestArrayRanges(t *testing.T) {
	const start = "[\r\n\t1, // one,\r\n\t// two\r\n\t2,\r\n\t// end\r\n]"
	d := parse(t, start)
	check(t, d, d.At().Insert(1, 3), "[\r\n\t1, // one,\r\n\t3,\r\n\t// two\r\n\t2,\r\n\t// end\r\n]")
	check(t, d, d.At(1).Delete(), start)
	check(t, d, d.At(1).Delete(), "[\r\n\t1, // one,\r\n\t// end\r\n]")
	check(t, d, d.At().Append(4), "[\r\n\t1, // one,\r\n\t4,\r\n\t// end\r\n]")
	check(t, d, d.At(0).Delete(), "[\r\n\t4,\r\n\t// end\r\n]")
	check(t, d, d.At(0).Delete(), "[\r\n\t// end\r\n]")
}

func TestSeparatorOwnership(t *testing.T) {
	for _, tc := range []struct {
		src, want string
		index     int
	}{
		{`[1, 2, 3]`, `[1, 3]`, 1},
		{`[1, 2, 3]`, `[1, 2]`, 2},
		{`[1, 2, 3,]`, `[1, 2,]`, 2},
		{"[1, // keep\n 2]", "[1 // keep\n]", 1},
		{"[1,\n // detached\n\n // drop\n 2\n]", "[1\n // detached\n\n]", 1},
		{`[1 /* , */, 2]`, `[1 /* , */]`, 1},
		{"[\n1,\n   2\n]", "[\n   2\n]", 0},
	} {
		d := parse(t, tc.src)
		check(t, d, d.At(tc.index).Delete(), tc.want)
	}
}

func TestAppendAfterBlockLineComment(t *testing.T) {
	d := parse(t, "{\n  \"a\": 1 /* units */\n}")
	check(t, d, d.At("b").Set(2), "{\n  \"a\": 1 /* units */,\n  \"b\": 2\n}")
	wantLine(t, d.At("a"), "units")
	wantLine(t, d.At("b"), "")

	d = parse(t, "[1 /* one */]")
	check(t, d, d.At().Append(2), "[1 /* one */, 2]")
	wantLine(t, d.At(0), "one")
	wantLine(t, d.At(1), "")

	d = parse(t, `{"a": 1, /* c */}`)
	wantLine(t, d.At("a"), "c")
	check(t, d, d.At("b").Set(2), `{"a": 1 /* c */, "b": 2,}`)
	wantLine(t, d.At("a"), "c")
	wantLine(t, d.At("b"), "")

	d = parse(t, "{\n \"x\": 1,  /* note */\n // tail\n}")
	check(t, d, d.At("y").Set(2), "{\n \"x\": 1  /* note */,\n \"y\": 2,\n // tail\n}")
	wantLine(t, d.At("x"), "note")
	if c, err := d.At().Comments(); err != nil || !reflect.DeepEqual(c.Foot, []string{"tail"}) {
		t.Fatal(c, err)
	}
}

func TestAppendBeforeForeignSameLineComment(t *testing.T) {
	for _, src := range []string{`[1 /* x */, /* c */]`, `[1 /* x */ /* y */]`, "[1 /* x */ // y\n]"} {
		d := parse(t, src)
		if err := d.At().Append(2); !errors.Is(err, intact.ErrUnsupported) {
			t.Fatalf("%s: %v", src, err)
		}
		check(t, d, nil, src)
	}
}

func TestInsertBeforeSameLineHeadComment(t *testing.T) {
	const src = `[ /* h */ 1, 2 ]`
	d := parse(t, src)
	err := d.At().Insert(0, 9)
	if !errors.Is(err, intact.ErrUnsupported) || !strings.Contains(err.Error(), "lose its owner") {
		t.Fatal(err)
	}
	check(t, d, nil, src)
}

func TestInsertBeforeHeadCommentLine(t *testing.T) {
	d := parse(t, "[\n  // h\n  1\n]")
	check(t, d, d.At().Insert(0, 9), "[\n  9,\n  // h\n  1\n]")
	c, err := d.At(1).Comments()
	if err != nil || !slices.Equal(c.Head, []string{"h"}) {
		t.Fatalf("head %q, %v", c.Head, err)
	}
}
