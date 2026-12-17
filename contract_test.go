package intact_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
	"github.com/dgavrilov/intact/jsonc"
	"github.com/dgavrilov/intact/toml"
	"github.com/dgavrilov/intact/yaml"
)

func TestContract(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		parse     func([]byte, ...intact.Option) (*ini.Document, error)
	}{
		{"ini", "; header\r\n\n[app]\r\nx  =  old  ; keep\nz=other", ini.Parse},
		{"jsonc", "{\r\n // header\n \"app\": {\"x\" : \"old\", \"z\": \"other\"},\r\n}", jsonc.Parse},
		{"toml", "# header\r\n\n[app]\r\nx  =  'old'  # keep\nz='other'", toml.Parse},
		{"yaml", "# header\r\n\napp:\r\n  x: old  # keep\n  z: other", yaml.Parse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := []byte(tc.src)
			d, err := tc.parse(in)
			if err != nil {
				t.Fatal(err)
			}
			clear(in)
			check := func(want string) {
				t.Helper()
				out, e := d.Bytes()
				if e != nil || string(out) != want {
					t.Fatalf("got %q (%v), want %q", out, e, want)
				}
				clear(out)
				var buf bytes.Buffer
				n, e := d.WriteTo(&buf)
				if e != nil || n != int64(len(want)) || buf.String() != want {
					t.Fatalf("write %q, %d, %v", buf.String(), n, e)
				}
			}
			x := d.At("app", "x")
			if err = x.Set("old"); err != nil {
				t.Fatal(err)
			}
			if err = d.At("app", "absent").Delete(); err != nil {
				t.Fatal(err)
			}
			if d.Modified() {
				t.Fatal("no-op modified document")
			}
			check(tc.src)
			if _, err = x.AsInt(); !errors.Is(err, intact.ErrTypeMismatch) {
				t.Fatal(err)
			}
			if err = d.At("missing", "key").Set("a"); !errors.Is(err, intact.ErrNotFound) {
				t.Fatal(err)
			}
			if err = x.Rename("z"); !errors.Is(err, intact.ErrAlreadyExists) {
				t.Fatal(err)
			}
			var stale ini.Node
			err = d.Edit(func(root ini.Node) error {
				stale = root.At("app", "x")
				if e := stale.Set("new"); e != nil {
					return e
				}
				if got, e := stale.AsString(); e != nil || got != "new" {
					t.Fatal(got, e)
				}
				_ = root.At("app", "x", 0).Delete()
				return nil
			})
			if err == nil {
				t.Fatal("ignored mutation did not abort")
			}
			check(tc.src)
			if _, err := stale.Value(); err == nil {
				t.Fatal("expired node usable")
			}
			if err := d.Edit(func(root ini.Node) error { return root.At("app", "x").Set("new") }); err != nil {
				t.Fatal(err)
			}
			check(strings.Replace(tc.src, "old", "new", 1))
			if got, e := x.AsString(); got != "new" || e != nil || !d.Modified() {
				t.Fatal(got, e)
			}
		})
	}
}
