package jsonc_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
)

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
