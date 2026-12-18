package ini_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
)

func TestErrorPosition(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, src, want string }{
		{name: "NUL in comment", src: "x=1\r\n; я\x00", want: "2, column 4: unexpected NUL"},
		{name: "bare CR", src: "\n名=𐐀\rtext", want: "2, column 4: unexpected CR"},
		{name: "header", src: "[名\r\n", want: "1, column 3: missing ]"},
		{name: "delimiter", src: "\tимя", want: "1, column 5: missing delimiter"},
		{name: "empty section", src: "[  ]", want: "1, column 4: invalid section"},
		{name: "empty key", src: "  : x", want: "1, column 3: invalid key"},
		{name: "duplicate section", src: "[a]\n [ a ]", want: "2, column 4: duplicate section"},
		{name: "root conflict", src: "a=1\n[a]", want: "2, column 2: duplicate section"},
		{name: "duplicate key", src: "[a]\nx=1\n  x:2", want: "3, column 3: duplicate key"},
		{name: "section tail", src: "[名]  x", want: "1, column 6: invalid section tail"},
		{name: "quote", src: "я= 'text", want: "1, column 4: unclosed quoted value"},
		{name: "quote tail", src: `я="名" x`, want: "1, column 7: unexpected text after quote"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ini.Parse([]byte(tc.src))
			want := "INI: line " + tc.want
			if !errors.Is(err, intact.ErrSyntax) || !strings.Contains(err.Error(), want) {
				t.Fatalf("want syntax error containing %q, got %v", want, err)
			}
		})
	}
}

func TestValueComments(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, src, value, comment string }{
		{name: "single", src: `x='it''s;here'# note`, value: "it's;here", comment: "note"},
		{name: "double", src: `x:"a""#b"; note`, value: `a"#b`, comment: "note"},
		{name: "bare", src: "x=#abc;def\t# end", value: "#abc;def", comment: "end"},
		{name: "empty", src: "x= ; note", comment: "note"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := parse(t, tc.src)
			x := d.At("x")
			v, err := x.AsString()
			must(t, err)
			c, err := x.Comments()
			must(t, err)
			if v != tc.value || c.Line != tc.comment {
				t.Fatalf("got value %q and comment %q", v, c.Line)
			}
		})
	}
}
