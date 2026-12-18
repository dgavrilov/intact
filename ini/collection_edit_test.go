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
