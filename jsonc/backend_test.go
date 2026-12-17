package jsonc_test

import (
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc"
)

func parse(t *testing.T, src string) *jsonc.Document {
	t.Helper()
	d, err := jsonc.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func check(t *testing.T, d *jsonc.Document, err error, want string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	out, err := d.Bytes()
	if err != nil || string(out) != want {
		t.Fatalf("got %q (%v), want %q", out, err, want)
	}
}

func TestLiteralKeys(t *testing.T) {
	const src = `/* pre */ {"\u0061.b" /* key */ : /* v */ 1.00e+2, "x":null,}`
	d := parse(t, src)
	n := d.At("a.b")
	if raw, err := n.Raw(); err != nil || string(raw) != "1.00e+2" {
		t.Fatal(string(raw), err)
	}
	check(t, d, n.Set(100.0), src)
	check(t, d, n.Set(2.0), `/* pre */ {"\u0061.b" /* key */ : /* v */ 2.0, "x":null,}`)
	if n.Kind() != intact.Float {
		t.Fatal(n.Kind())
	}
	check(t, d, n.Rename(`"/`), `/* pre */ {"\"/" /* key */ : /* v */ 2.0, "x":null,}`)
	check(t, d, d.At("new").Set(nil), `/* pre */ {"\"/" /* key */ : /* v */ 2.0, "x":null, "new":null,}`)
}
