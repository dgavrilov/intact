package core_test

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

var errBroken = errors.New("broken output")

// stub parses only known texts and returns a fixed edit result.
// An empty out rejects the edit with errRecorded.
type stub struct {
	roots    map[string]*core.Item
	comments map[string]intact.Comments
	changes  *[]core.Change
	out      string
}

func (s stub) Parse(text []byte) (*core.Item, error) {
	x, ok := s.roots[string(text)]
	if !ok {
		return nil, errBroken
	}
	return x, nil
}

func (s stub) Apply(_ []byte, _ *core.Item, c core.Change) ([]byte, error) {
	if s.changes != nil {
		*s.changes = append(*s.changes, c)
	}
	if s.out == "" {
		return nil, errRecorded
	}
	return []byte(s.out), nil
}

func (s stub) Comments(text []byte, _ *core.Item, _ []any, _ *core.Item) (intact.Comments, error) {
	return s.comments[string(text)], nil
}

func scalar(kind intact.Kind, v any) *core.Item { return &core.Item{Kind: kind, Scalar: v} }

func object(keys []string, children ...*core.Item) *core.Item {
	return &core.Item{Kind: intact.Object, Keys: keys, Children: children}
}

func TestSetJSONNumber(t *testing.T) {
	t.Parallel()
	var log []string
	d, err := core.Parse(jsonBackend{log: &log}, []byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if err = d.At("a").Set(json.Number("1")); err != nil || len(log) != 0 {
		t.Fatalf("same number: %v, calls %v", err, log)
	}
	if err = d.At("a").Set(json.Number("2")); err != nil {
		t.Fatalf("new number: %v", err)
	}
	if got, _ := d.Bytes(); string(got) != `{"a":2}` {
		t.Fatalf("got %s", got)
	}
}

func TestDecodeUnsupported(t *testing.T) {
	t.Parallel()
	for _, f := range []float64{math.NaN(), math.Inf(1)} {
		root := object([]string{"a"}, scalar(intact.Float, f))
		d, err := core.Parse(stub{roots: map[string]*core.Item{"x": root}}, []byte("x"))
		if err != nil {
			t.Fatal(err)
		}
		var v any
		err = d.At().Decode(&v)
		var cause *json.UnsupportedValueError
		if !errors.Is(err, intact.ErrUnsupported) || !errors.As(err, &cause) {
			t.Fatalf("%v: %v", f, err)
		}
	}
}

func TestSetTimeOffset(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("A", 3*3600))
	tests := []struct {
		name   string
		v      time.Time
		change bool
	}{
		{"same", at, false},
		{"same offset", at.In(time.FixedZone("B", 3*3600)), false},
		{"other offset", at.UTC(), true},
		{"other instant", at.Add(time.Second), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var changes []core.Change
			root := object([]string{"t"}, scalar(intact.DateTime, at))
			d, err := core.Parse(stub{roots: map[string]*core.Item{"x": root}, changes: &changes}, []byte("x"))
			if err != nil {
				t.Fatal(err)
			}
			err = d.At("t").Set(tt.v)
			if tt.change != errors.Is(err, errRecorded) || tt.change != (len(changes) == 1) {
				t.Fatalf("got %v, %d calls", err, len(changes))
			}
		})
	}
}

func TestUnchangedMultilineComment(t *testing.T) {
	t.Parallel()
	head := []string{"License\n   text"}
	var changes []core.Change
	root := object([]string{"a"}, scalar(intact.Integer, int64(1)))
	b := stub{
		roots:    map[string]*core.Item{"x": root},
		comments: map[string]intact.Comments{"x": {Head: head}},
		changes:  &changes,
	}
	d, err := core.Parse(b, []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	if err = d.At().SetLineComment("x"); !errors.Is(err, errRecorded) {
		t.Fatalf("line: %v", err)
	}
	if len(changes) != 1 || changes[0].Comments.Line != "x" || changes[0].Comments.Head[0] != head[0] {
		t.Fatalf("changes: %+v", changes)
	}
	if err = d.At().SetHeadComment("new\nhead"); !errors.Is(err, intact.ErrUnsupported) || len(changes) != 1 {
		t.Fatalf("head: %v", err)
	}
}

func TestReparseFailure(t *testing.T) {
	t.Parallel()
	root := object([]string{"a"}, scalar(intact.Integer, int64(1)))
	d, err := core.Parse(stub{roots: map[string]*core.Item{"x": root}, out: "y"}, []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	err = d.At("a").Set(2)
	if !errors.Is(err, intact.ErrUnsupported) || !errors.Is(err, errBroken) || errors.Is(err, intact.ErrSyntax) {
		t.Fatalf("got %v", err)
	}
	if d.Modified() {
		t.Fatal("failed edit modified document")
	}
}

func TestVerifyFootprint(t *testing.T) {
	t.Parallel()
	entry := func(v int64, from, to int) *core.Item {
		x := scalar(intact.Integer, v)
		x.Start, x.End, x.From, x.To = from+1, to, from, to
		return x
	}
	ab := []string{"a", "b"}
	base := object(ab, entry(1, 0, 2), entry(2, 2, 4))
	tests := []struct {
		name, out string
		root      *core.Item
		edit      func(*core.Document) error
		ok        bool
	}{
		{"inside target", "A9B2", object(ab, entry(9, 0, 2), entry(2, 2, 4)),
			func(d *core.Document) error { return d.At("a").Set(9) }, true},
		{"touches sibling", "A9b2", object(ab, entry(9, 0, 2), entry(2, 2, 4)),
			func(d *core.Document) error { return d.At("a").Set(9) }, false},
		{"delete gap", "B2", object([]string{"b"}, entry(2, 0, 2)),
			func(d *core.Document) error { return d.At("a").Delete() }, true},
		{"add in gap", "A1C3B2", object([]string{"a", "b", "c"}, entry(1, 0, 2), entry(2, 4, 6), entry(3, 2, 4)),
			func(d *core.Document) error { return d.At("c").Set(3) }, true},
		{"add splits sibling", "A1B C3", object([]string{"a", "b", "c"}, entry(1, 0, 2), entry(2, 2, 4), entry(3, 4, 6)),
			func(d *core.Document) error { return d.At("c").Set(3) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d, err := core.Parse(stub{roots: map[string]*core.Item{"A1B2": base, tt.out: tt.root}, out: tt.out}, []byte("A1B2"))
			if err != nil {
				t.Fatal(err)
			}
			err = tt.edit(d)
			if tt.ok != (err == nil) || err != nil && !errors.Is(err, intact.ErrUnsupported) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestVerifyWholeTree(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("A", 3600))
	array := func(v ...int64) *core.Item {
		x := &core.Item{Kind: intact.Array}
		for _, e := range v {
			x.Children = append(x.Children, scalar(intact.Integer, e))
		}
		return x
	}
	ab := []string{"a", "b"}
	base := object(ab, scalar(intact.Integer, int64(1)), array(1, 2))
	tests := []struct {
		name string
		edit func(*core.Document) error
		root *core.Item
		ok   bool
	}{
		{"set", func(d *core.Document) error { return d.At("a").Set(2) },
			object(ab, scalar(intact.Integer, int64(2)), array(1, 2)), true},
		{"set reorders keys", func(d *core.Document) error { return d.At("a").Set(2) },
			object([]string{"b", "a"}, array(1, 2), scalar(intact.Integer, int64(2))), false},
		{"set side effect", func(d *core.Document) error { return d.At("a").Set(2) },
			object(ab, scalar(intact.Integer, int64(2)), array(1, 3)), false},
		{"set extra key", func(d *core.Document) error { return d.At("a").Set(2) },
			object([]string{"a", "b", "c"}, scalar(intact.Integer, int64(2)), array(1, 2), scalar(intact.Null, nil)), false},
		{"add", func(d *core.Document) error { return d.At("c").Set(true) },
			object([]string{"a", "b", "c"}, scalar(intact.Integer, int64(1)), array(1, 2), scalar(intact.Bool, true)), true},
		{"delete key side effect", func(d *core.Document) error { return d.At("a").Delete() },
			object([]string{"b"}, array(1)), false},
		{"delete index", func(d *core.Document) error { return d.At("b", 0).Delete() },
			object(ab, scalar(intact.Integer, int64(1)), array(2)), true},
		{"delete wrong index", func(d *core.Document) error { return d.At("b", 0).Delete() },
			object(ab, scalar(intact.Integer, int64(1)), array(1)), false},
		{"rename", func(d *core.Document) error { return d.At("a").Rename("c") },
			object([]string{"c", "b"}, scalar(intact.Integer, int64(1)), array(1, 2)), true},
		{"rename changes value", func(d *core.Document) error { return d.At("a").Rename("c") },
			object([]string{"c", "b"}, scalar(intact.Float, 1.0), array(1, 2)), false},
		{"insert", func(d *core.Document) error { return d.At("b").Insert(1, 5) },
			object(ab, scalar(intact.Integer, int64(1)), array(1, 5, 2)), true},
		{"insert reorders", func(d *core.Document) error { return d.At("b").Insert(1, 5) },
			object(ab, scalar(intact.Integer, int64(1)), array(1, 2, 5)), false},
		{"comment changes value", func(d *core.Document) error { return d.At("a").SetLineComment("c") },
			object(ab, scalar(intact.Integer, int64(2)), array(1, 2)), false},
		{"comment", func(d *core.Document) error { return d.At("a").SetLineComment("c") }, base, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := stub{
				roots:    map[string]*core.Item{"x": base, "y": tt.root},
				comments: map[string]intact.Comments{"y": {Line: "c"}},
				out:      "y",
			}
			d, err := core.Parse(b, []byte("x"))
			if err != nil {
				t.Fatal(err)
			}
			err = tt.edit(d)
			if tt.ok != (err == nil) || err != nil && !errors.Is(err, intact.ErrUnsupported) {
				t.Fatalf("got %v", err)
			}
			if d.Modified() != tt.ok {
				t.Fatalf("modified %v", d.Modified())
			}
		})
	}
	nan := object([]string{"f", "z", "t"}, scalar(intact.Float, math.NaN()), scalar(intact.Float, 0.0), scalar(intact.DateTime, at))
	scalars := []struct {
		name string
		root *core.Item
		ok   bool
	}{
		{"same", object([]string{"f", "z", "t"}, scalar(intact.Float, math.NaN()), scalar(intact.Float, 0.0), scalar(intact.DateTime, at)), true},
		{"negative zero", object([]string{"f", "z", "t"}, scalar(intact.Float, math.NaN()), scalar(intact.Float, math.Copysign(0, -1)), scalar(intact.DateTime, at)), false},
		{"offset", object([]string{"f", "z", "t"}, scalar(intact.Float, math.NaN()), scalar(intact.Float, 0.0), scalar(intact.DateTime, at.UTC())), false},
	}
	for _, tt := range scalars {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := stub{
				roots:    map[string]*core.Item{"x": nan, "y": tt.root},
				comments: map[string]intact.Comments{"y": {Line: "c"}},
				out:      "y",
			}
			d, err := core.Parse(b, []byte("x"))
			if err != nil {
				t.Fatal(err)
			}
			if err = d.At().SetLineComment("c"); tt.ok != (err == nil) {
				t.Fatalf("got %v", err)
			}
		})
	}
}
