package ini_test

import (
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
)

func TestDeleteKeepsDetachedBlocks(t *testing.T) {
	t.Parallel()
	const before = "[a]\r\nk=1\r\n"
	const section = "; section\r\n[s]\r\nx=1\r\n"
	const detached = "\r\n; independent\r\n# second\r\n\r\n"
	const after = "; next\r\n[b]\r\nk=2\r\n"
	const src = before + section + detached + "; key\r\ny=2\r\n; foot\r\n\r\n" + after
	for _, replace := range []bool{false, true} {
		d := parse(t, src)
		if replace {
			must(t, d.At().Set(map[string]map[string]string{"a": {"k": "1"}, "b": {"k": "2"}}))
		} else {
			must(t, d.At("s").Delete())
		}
		exact(t, d, before+detached+"\r\n"+after)
	}
}

func TestRootInsertionAfterBanner(t *testing.T) {
	t.Parallel()
	const banner = "; configuration\r\n# manual\r\n\r\n"
	const section = "; editor\r\n[editor]\r\nx=1"
	for _, replace := range []bool{false, true} {
		d := parse(t, banner+section)
		if replace {
			must(t, d.At().Set(map[string]any{"version": "2", "editor": map[string]string{"x": "1"}}))
		} else {
			must(t, d.At("version").Set("2"))
		}
		exact(t, d, banner+"version=2\r\n"+section)
	}
	d := parse(t, banner)
	must(t, d.At("x").Set("1"))
	exact(t, d, banner+"x=1\r\n")
}

func TestReplacementSectionUsesSurvivingLineEnding(t *testing.T) {
	t.Parallel()
	d := parse(t, "top=1\r\n[old]\nx=2")
	must(t, d.At().Set(map[string]any{"top": "1", "new": map[string]string{"y": "3"}}))
	exact(t, d, "top=1\r\n[new]\r\ny=3")
}

func TestNewKeysFollowNearestKey(t *testing.T) {
	t.Parallel()
	section := map[string]any{"k": "v"}
	for _, tc := range []struct {
		name, src, want string
		path            []any
		val             any
	}{
		{"previous section", "[a]\n  x = 1\n[b]\n", "[a]\n  x = 1\n[b]\n  z = 3\n", []any{"b", "z"}, "3"},
		{"next section", "[a]\n[b]\n\tx\t: 1\n", "[a]\n\tz\t: 3\n[b]\n\tx\t: 1\n", []any{"a", "z"}, "3"},
		{"root without section indent", "[a]\n  x = 1\n", "n = w\n[a]\n  x = 1\n", []any{"n"}, "w"},
		{"section without root indent", " r : 1\n[a]\n", " r : 1\n[a]\nz : 3\n", []any{"a", "z"}, "3"},
		{"new section", "[a]\n  x = 1\n", "[a]\n  x = 1\n[c]\n  k = v\n", []any{"c"}, section},
		{"no keys", "[a]\n[b]\n", "[a]\n[b]\nz=3\n", []any{"b", "z"}, "3"},
		{"blank between sections", "[a]\nx = 1\n\n[b]\ny = 2\n", "[a]\nx = 1\n\n[b]\ny = 2\n\n[c]\nk = v\n", []any{"c"}, section},
		{"blank after root keys", "k = 1\n\n[a]\n", "k = 1\n\n[a]\n\n[c]\nk = v\n", []any{"c"}, section},
		{"blank after banner only", "; h\n\n[a]\ny=2\n", "; h\n\n[a]\ny=2\n[c]\nk=v\n", []any{"c"}, section},
		{"no blank between sections", "[a]\nx=1\n[b]\ny=2", "[a]\nx=1\n[b]\ny=2\n[c]\nk=v", []any{"c"}, section},
		{
			"replaced root", "[a]\nx = 1\n\n[b]\n", "[a]\nx = 1\n\n[b]\n\n[c]\nk = v\n", nil,
			map[string]any{"a": map[string]any{"x": "1"}, "b": map[string]any{}, "c": section},
		},
		{"replaced keys", "[a]\n  x : 1\n", "[a]\n  y : 2\n", []any{"a"}, map[string]any{"y": "2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := parse(t, tc.src)
			must(t, d.At(tc.path...).Set(tc.val))
			exact(t, d, tc.want)
		})
	}
}

func TestBatchLayoutAndRollback(t *testing.T) {
	t.Parallel()
	const src = "top=yes\r\n[s]\n  a : 'old' # stay\r\n  b : drop\r\n; foot\r\n\n[t]\nx=1"
	d := parse(t, src)
	fields := map[string]any{"a": "it's", "c": "#hash", "d": "last", "z": "invalid\nvalue"}
	if err := d.At("s").Set(fields); !errors.Is(err, intact.ErrUnsupported) {
		t.Fatalf("invalid field: %v", err)
	}
	exact(t, d, src)
	delete(fields, "z")
	must(t, d.At("s").Set(fields))
	exact(t, d, "top=yes\r\n[s]\n  a : 'it''s' # stay\r\n  c : \"#hash\"\r\n  d : last\r\n; foot\r\n\n[t]\nx=1")
}
