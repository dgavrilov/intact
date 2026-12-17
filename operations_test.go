package intact_test

import (
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc"
	"github.com/dgavrilov/intact/toml"
	"github.com/dgavrilov/intact/yaml"
)

func TestArrayContract(t *testing.T) {
	for _, tc := range []struct {
		name   string
		newDoc func(...intact.Option) (*jsonc.Document, error)
	}{{"jsonc", jsonc.New}, {"toml", toml.New}, {"yaml", yaml.New}} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := tc.newDoc()
			if err != nil {
				t.Fatal(err)
			}
			a := d.At("numbers")
			if err = a.Set([]int{1, 3}); err != nil {
				t.Fatal(err)
			}
			second := a.At(1)
			if err = a.Insert(1, 2); err != nil {
				t.Fatal(err)
			}
			if got, e := second.AsInt(); e != nil || got != 2 {
				t.Fatalf("position 1: %v, %v", got, e)
			}
			if err = a.Append(4); err != nil {
				t.Fatal(err)
			}
			if err = a.At(0).Delete(); err != nil {
				t.Fatal(err)
			}
			var values []int64
			for i, node := range a.Elements() {
				v, e := node.AsInt()
				if e != nil || i != len(values) {
					t.Fatal(i, e)
				}
				values = append(values, v)
			}
			if !slices.Equal(values, []int64{2, 3, 4}) {
				t.Fatal(values)
			}
			if e := a.At(3).Set(5); !errors.Is(e, intact.ErrOutOfRange) {
				t.Fatal(e)
			}
			if e := a.Insert(-1, 0); !errors.Is(e, intact.ErrOutOfRange) {
				t.Fatal(e)
			}
			if _, e := a.At(true).Value(); !errors.Is(e, intact.ErrInvalidPath) {
				t.Fatal(e)
			}
			if err = a.Rename("items"); err != nil {
				t.Fatal(err)
			}
			if a.Exists() {
				t.Fatal("old path still exists")
			}
			if size, e := d.At("items").Len(); size != 3 || e != nil {
				t.Fatal(size, e)
			}
		})
	}
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }
func TestRollbackAndOwnership(t *testing.T) {
	d, err := jsonc.Parse([]byte(`{"a":1,"b":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if !d.At("b").Exists() || d.At("b").Kind() != intact.Null || d.At("c").Kind() != intact.Missing {
		t.Fatal("missing and null conflated")
	}
	func() {
		defer func() {
			if recover() != "stop" {
				t.Fatal("panic swallowed")
			}
		}()
		_ = d.Edit(func(root jsonc.Node) error {
			if e := root.At("a").Set(2); e != nil {
				t.Fatal(e)
			}
			panic("stop")
		})
	}()
	if d.Modified() {
		t.Fatal("panic published mutation")
	}
	if e := d.At("a").Set(3); e != nil {
		t.Fatal(e)
	}
	err = d.Edit(func(jsonc.Node) error { _ = d.At("a").Set(9); return nil })
	if !errors.Is(err, intact.ErrTransaction) {
		t.Fatal(err)
	}
	if v, e := d.At("a").AsInt(); v != 3 || e != nil {
		t.Fatal(v, e)
	}
	if _, err = d.WriteTo(shortWriter{}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
}
