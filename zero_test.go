package intact_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc"
)

func TestZeroDocument(t *testing.T) {
	var d jsonc.Document
	var zero jsonc.Node
	for name, n := range map[string]jsonc.Node{"root": d.At(), "path": d.At("a", 0), "zero node": zero} {
		t.Run(name, func(t *testing.T) {
			if n.Exists() || n.Kind() != intact.Missing {
				t.Fatal("zero document has a value")
			}
			if _, err := n.Len(); !errors.Is(err, intact.ErrInvalidPath) {
				t.Fatal(err)
			}
			for _, m := range n.Members() {
				t.Fatalf("member %v", m)
			}
			for _, e := range n.Elements() {
				t.Fatalf("element %v", e)
			}
			calls := []func() error{
				func() error { _, err := n.Value(); return err },
				func() error { _, err := n.Raw(); return err },
				func() error { _, err := n.AsString(); return err },
				func() error { _, err := n.Comments(); return err },
				func() error { var v any; return n.Decode(&v) },
				func() error { return n.Set(1) },
				n.Delete,
				func() error { return n.Rename("b") },
				func() error { return n.Append(1) },
				func() error { return n.SetLineComment("c") },
			}
			for i, call := range calls {
				if err := call(); !errors.Is(err, intact.ErrInvalidPath) {
					t.Fatalf("call %d: %v", i, err)
				}
			}
		})
	}
	if err := d.Edit(func(jsonc.Node) error { return nil }); !errors.Is(err, intact.ErrInvalidPath) {
		t.Fatal(err)
	}
	if out, err := d.Bytes(); !errors.Is(err, intact.ErrInvalidPath) || out != nil || d.Modified() {
		t.Fatalf("bytes %q, %v", out, err)
	}
	var buf bytes.Buffer
	if n, err := d.WriteTo(&buf); n != 0 || !errors.Is(err, intact.ErrInvalidPath) {
		t.Fatal(n, err)
	}
}
