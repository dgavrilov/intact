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
	t.Run("ini", func(t *testing.T) { contract(t, ini.Parse, "; header\r\n\n[app]\r\nx  =  old  ; keep\nz=other") })
	t.Run("jsonc", func(t *testing.T) {
		contract(t, jsonc.Parse, "{\r\n // header\n \"app\": {\"x\" : \"old\", \"z\": \"other\"},\r\n}")
	})
	t.Run("toml", func(t *testing.T) { contract(t, toml.Parse, "# header\r\n\n[app]\r\nx  =  'old'  # keep\nz='other'") })
	t.Run("yaml", func(t *testing.T) { contract(t, yaml.Parse, "# header\r\n\napp:\r\n  x: old  # keep\n  z: other") })
}

func contract[D document[N], N node[N]](t *testing.T, parse parser[D], src string) {
	t.Helper()
	in := []byte(src)
	d, err := parse(in)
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
	check(src)
	if _, err = x.AsInt(); !errors.Is(err, intact.ErrTypeMismatch) {
		t.Fatal(err)
	}
	if err = d.At("missing", "key").Set("a"); !errors.Is(err, intact.ErrNotFound) {
		t.Fatal(err)
	}
	if err = x.Rename("z"); !errors.Is(err, intact.ErrAlreadyExists) {
		t.Fatal(err)
	}
	var stale N
	err = d.Edit(func(root N) error {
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
	check(src)
	if _, err := stale.Value(); err == nil {
		t.Fatal("expired node usable")
	}
	if err := d.Edit(func(root N) error { return root.At("app", "x").Set("new") }); err != nil {
		t.Fatal(err)
	}
	check(strings.Replace(src, "old", "new", 1))
	if got, e := x.AsString(); got != "new" || e != nil || !d.Modified() {
		t.Fatal(got, e)
	}
}
