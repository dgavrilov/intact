package ini_test

import (
	"slices"
	"testing"

	"github.com/dgavrilov/intact/ini"
)

func footOf(t *testing.T, d *ini.Document, path ...any) []string {
	t.Helper()
	c, e := d.At(path...).Comments()
	must(t, e)
	return c.Foot
}

func TestDetachedRootComment(t *testing.T) {
	d := parse(t, "; header\n\n[s]\nx=1\n")
	if f := footOf(t, d); len(f) != 0 {
		t.Fatalf("root foot %q", f)
	}
}

func TestFootPositions(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		path      []any
		foot      []string
		want      string
	}{
		{"root after keys", "x=1\n\n[a]\ny=2\n", nil, []string{"f"}, "x=1\n; f\n\n[a]\ny=2\n"},
		{"root before header", "x=1\n[a]\n", nil, []string{"f"}, "x=1\n; f\n\n[a]\n"},
		{"root replace", "x=1\n# old\n\n[a]\n", nil, []string{"new"}, "x=1\n# new\n\n[a]\n"},
		{"root clear", "x=1\n; old\n\n[a]\n", nil, nil, "x=1\n\n[a]\n"},
		{"root without sections", "; c\n\n", nil, []string{"f"}, "; c\n\n; f\n"},
		{"inner replace", "[a]\nx=1\n; f\n\n[b]\n", []any{"a"}, []string{"g"}, "[a]\nx=1\n; g\n\n[b]\n"},
		{"inner clear", "[a]\nx=1\n; f\n\n[b]\n", []any{"a"}, nil, "[a]\nx=1\n\n[b]\n"},
		{"inner before blank", "[a]\nx=1\n\n[b]\n", []any{"a"}, []string{"g"}, "[a]\nx=1\n; g\n\n[b]\n"},
		{"inner before head", "[a]\nx=1\n; h\n[b]\n", []any{"a"}, []string{"g"}, "[a]\nx=1\n; g\n\n; h\n[b]\n"},
		{"inner crlf", "[a]\r\nx=1\r\n[b]\r\n", []any{"a"}, []string{"g"}, "[a]\r\nx=1\r\n; g\r\n\r\n[b]\r\n"},
		{"empty section", "[a]\n[b]\n", []any{"a"}, []string{"g"}, "[a]\n; g\n\n[b]\n"},
		{"last before blank", "[s]\na=1\n\n", []any{"s"}, []string{"g"}, "[s]\na=1\n; g\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := parse(t, tc.src)
			must(t, d.At(tc.path...).SetFootComment(tc.foot...))
			exact(t, d, tc.want)
			if f := footOf(t, parse(t, tc.want), tc.path...); !slices.Equal(f, tc.foot) {
				t.Fatalf("read back %q, want %q", f, tc.foot)
			}
		})
	}
}

func TestFootKeepsNextHead(t *testing.T) {
	d := parse(t, "[a]\nx=1\n; h\n[b]\n")
	must(t, d.At("a").SetFootComment("g"))
	c, e := d.At("b").Comments()
	must(t, e)
	if !slices.Equal(c.Head, []string{"h"}) {
		t.Fatalf("head %q", c.Head)
	}
}
