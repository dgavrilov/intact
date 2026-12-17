package core_test

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

var errRecorded = errors.New("recorded")

// recorder keeps the value that reaches Apply and rejects the edit.
type recorder struct {
	calls int
	value any
}

func (*recorder) Parse([]byte) (*core.Item, error) {
	return &core.Item{Kind: intact.Object, Keys: []string{"a"}, Children: []*core.Item{{Kind: intact.String, Scalar: "x"}}}, nil
}

func (r *recorder) Apply(_ []byte, _ *core.Item, c core.Change) ([]byte, error) {
	r.calls++
	r.value = c.Value
	return nil, errRecorded
}

func (*recorder) Comments([]byte, *core.Item, []any, *core.Item) (intact.Comments, error) {
	return intact.Comments{}, nil
}

type (
	label   string
	keyName string
	point   struct{ X int }
)

func nest(depth int) any {
	v := any(1)
	for range depth {
		v = []any{v}
	}
	return v
}

func TestNormalize(t *testing.T) {
	t.Parallel()
	cyclic := []any{nil}
	cyclic[0] = cyclic
	loop := map[string]any{}
	loop["a"] = loop
	tests := []struct {
		name string
		in   any
		want any
	}{
		{"nil", nil, nil},
		{"string", "s", "s"},
		{"named string", label("n"), "n"},
		{"int", 1, int64(1)},
		{"int8", int8(-8), int64(-8)},
		{"int16", int16(16), int64(16)},
		{"int32", int32(32), int64(32)},
		{"int64", int64(math.MinInt64), int64(math.MinInt64)},
		{"uint", uint(1), int64(1)},
		{"uint8", uint8(8), int64(8)},
		{"uint16", uint16(16), int64(16)},
		{"uint32", uint32(32), int64(32)},
		{"uint64", uint64(math.MaxInt64), int64(math.MaxInt64)},
		{"bool", true, true},
		{"float32", float32(1.5), 1.5},
		{"float64", 2.0, 2.0},
		{"number", json.Number("1e999"), json.Number("1e999")},
		{"number int", json.Number("-2"), int64(-2)},
		{"number float", json.Number("1.5"), 1.5},
		{"number exponent", json.Number("1e2"), 100.0},
		{"number past int64", json.Number("9223372036854775808"), json.Number("9223372036854775808")},
		{"float past int64", json.Number("9223372036854775808.0"), 9223372036854775808.0},
		{"array", [2]int{1, 2}, []any{int64(1), int64(2)}},
		{"slice", []string{"a"}, []any{"a"}},
		{"empty slice", []int{}, []any{}},
		{"map", map[string]int{"k": 1}, map[string]any{"k": int64(1)}},
		{"named key", map[keyName]any{"k": []any{nil}}, map[string]any{"k": []any{nil}}},
		{"struct", point{X: 1}, point{X: 1}},
		{"depth limit", nest(256), nest(256)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := &recorder{}
			d, err := core.Parse(r, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err = d.At("a").Set(tt.in); !errors.Is(err, errRecorded) {
				t.Fatalf("set: %v", err)
			}
			if !reflect.DeepEqual(r.value, normalized(tt.want)) {
				t.Fatalf("got %#v, want %#v", r.value, tt.want)
			}
		})
	}
	failures := []struct {
		name string
		in   any
		want error
	}{
		{"uint overflow", uint64(math.MaxInt64) + 1, intact.ErrOutOfRange},
		{"nested uint overflow", []uint{math.MaxUint}, intact.ErrOutOfRange},
		{"depth", nest(257), intact.ErrUnsupported},
		{"cyclic slice", cyclic, intact.ErrUnsupported},
		{"cyclic map", loop, intact.ErrUnsupported},
		{"invalid string", "\xff", intact.ErrEncoding},
		{"invalid key", map[string]any{"\xff": 1}, intact.ErrEncoding},
		{"invalid value", map[string]any{"k": "\xff"}, intact.ErrEncoding},
		{"invalid element", []string{"\xff"}, intact.ErrEncoding},
		{"int key", map[int]int{1: 1}, intact.ErrTypeMismatch},
		{"pointer", new(int), intact.ErrUnsupported},
		{"chan", make(chan int), intact.ErrUnsupported},
		{"func", func() {}, intact.ErrUnsupported},
		{"complex", complex(1, 1), intact.ErrUnsupported},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := &recorder{}
			d, err := core.Parse(r, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err = d.At("a").Set(tt.in); !errors.Is(err, tt.want) || errors.Is(err, errRecorded) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if r.calls != 0 {
				t.Fatal("invalid value reached backend")
			}
		})
	}
}

// normalized converts the nested test value to the form that reaches Apply.
func normalized(v any) any {
	if a, ok := v.([]any); ok {
		out := make([]any, len(a))
		for i, e := range a {
			out[i] = normalized(e)
		}
		return out
	}
	if i, ok := v.(int); ok {
		return int64(i)
	}
	return v
}

func TestApplyNoOp(t *testing.T) {
	t.Parallel()
	r := &recorder{}
	d, err := core.Parse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	steps := []func() error{
		func() error { return d.At("a").Set("x") },
		func() error { return d.At("b").Delete() },
		func() error { return d.At("a").Rename("a") },
		func() error { return d.At("a").SetLineComment("") },
		func() error { return d.At("a").SetComments(intact.Comments{}) },
	}
	for i, step := range steps {
		if err = step(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if r.calls != 0 {
		t.Fatalf("no-op reached backend %d times", r.calls)
	}
}

func TestApply(t *testing.T) {
	t.Parallel()
	const src = `{"o":{"k":1,"m":2},"a":[1]}`
	tests := []struct {
		name string
		edit func(*core.Document) error
		want string
		err  error
	}{
		{"set new key", func(d *core.Document) error { return d.At("o", "n").Set("v") }, `{"o":{"k":1,"m":2,"n":"v"},"a":[1]}`, nil},
		{"set missing parent", func(d *core.Document) error { return d.At("x", "y").Set(1) }, src, intact.ErrNotFound},
		{"set null", func(d *core.Document) error { return d.At("o", "k").Set(nil) }, `{"o":{"k":null,"m":2},"a":[1]}`, nil},
		{"delete key", func(d *core.Document) error { return d.At("o", "k").Delete() }, `{"o":{"m":2},"a":[1]}`, nil},
		{"delete root", func(d *core.Document) error { return d.At().Delete() }, src, intact.ErrUnsupported},
		{"delete bad path", func(d *core.Document) error { return d.At("a", "x").Delete() }, src, intact.ErrTypeMismatch},
		{"rename", func(d *core.Document) error { return d.At("o", "k").Rename("z") }, `{"o":{"z":1,"m":2},"a":[1]}`, nil},
		{"rename existing", func(d *core.Document) error { return d.At("o", "k").Rename("m") }, src, intact.ErrAlreadyExists},
		{"rename invalid", func(d *core.Document) error { return d.At("o", "k").Rename("\xff") }, src, intact.ErrEncoding},
		{"rename element", func(d *core.Document) error { return d.At("a", 0).Rename("z") }, src, intact.ErrTypeMismatch},
		{"rename root", func(d *core.Document) error { return d.At().Rename("z") }, src, intact.ErrTypeMismatch},
		{"insert", func(d *core.Document) error { return d.At("a").Insert(0, 0) }, `{"o":{"k":1,"m":2},"a":[0,1]}`, nil},
		{"insert end", func(d *core.Document) error { return d.At("a").Insert(1, 2) }, `{"o":{"k":1,"m":2},"a":[1,2]}`, nil},
		{"insert negative", func(d *core.Document) error { return d.At("a").Insert(-1, 0) }, src, intact.ErrOutOfRange},
		{"insert past end", func(d *core.Document) error { return d.At("a").Insert(2, 0) }, src, intact.ErrOutOfRange},
		{"insert object", func(d *core.Document) error { return d.At("o").Insert(0, 0) }, src, intact.ErrTypeMismatch},
		{"insert invalid", func(d *core.Document) error { return d.At("a").Insert(0, "\xff") }, src, intact.ErrEncoding},
		{"append", func(d *core.Document) error { return d.At("a").Append("x") }, `{"o":{"k":1,"m":2},"a":[1,"x"]}`, nil},
		{"append object", func(d *core.Document) error { return d.At("o").Append(1) }, src, intact.ErrTypeMismatch},
		{"comment newline", func(d *core.Document) error { return d.At("o").SetLineComment("a\nb") }, src, intact.ErrUnsupported},
		{"comment invalid", func(d *core.Document) error { return d.At("o").SetHeadComment("\xff") }, src, intact.ErrUnsupported},
		{"comment nul", func(d *core.Document) error { return d.At("o").SetFootComment("\x00") }, src, intact.ErrUnsupported},
		{"comment missing", func(d *core.Document) error { return d.At("x").SetLineComment("c") }, src, intact.ErrNotFound},
		{"comment backend", func(d *core.Document) error { return d.At("o").SetHeadComment("c") }, src, intact.ErrUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d, err := core.Parse(jsonBackend{}, []byte(src))
			if err != nil {
				t.Fatal(err)
			}
			err = tt.edit(d)
			if tt.err == nil && err != nil || !errors.Is(err, tt.err) {
				t.Fatalf("got %v, want %v", err, tt.err)
			}
			got, _ := d.Bytes()
			if string(got) != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestApplyRejectNull(t *testing.T) {
	t.Parallel()
	d, err := core.Parse(strictBackend{}, []byte(`{"a":[1]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err = d.At("a", 0).Set(nil); !errors.Is(err, intact.ErrUnsupported) {
		t.Fatalf("set: %v", err)
	}
	if err = d.At("a").Append(nil); !errors.Is(err, intact.ErrUnsupported) {
		t.Fatalf("append: %v", err)
	}
	if d.Modified() {
		t.Fatal("rejected null modified document")
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()
	d, err := core.Parse(jsonBackend{}, []byte(`{"o":{"k":1},"a":[true]}`))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		path []any
		want error
	}{
		{[]any{"o", "k"}, nil},
		{[]any{"a", 0}, nil},
		{[]any{"x"}, intact.ErrNotFound},
		{[]any{"\xff"}, intact.ErrInvalidPath},
		{[]any{"a", "k"}, intact.ErrTypeMismatch},
		{[]any{"o", 0}, intact.ErrTypeMismatch},
		{[]any{"a", -1}, intact.ErrOutOfRange},
		{[]any{"o", -1}, intact.ErrOutOfRange},
		{[]any{"a", 1}, intact.ErrOutOfRange},
		{[]any{1.5}, intact.ErrInvalidPath},
		{[]any{"o", "k", "z"}, intact.ErrTypeMismatch},
	}
	for _, tt := range tests {
		_, err = d.At(tt.path...).Value()
		if tt.want == nil && err != nil || !errors.Is(err, tt.want) {
			t.Errorf("%v: got %v, want %v", tt.path, err, tt.want)
		}
	}
	if _, err = (core.Node{}).Value(); !errors.Is(err, intact.ErrInvalidPath) {
		t.Errorf("zero node: %v", err)
	}
	var kept core.Node
	if err = d.Edit(func(n core.Node) error { kept = n; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err = kept.Value(); !errors.Is(err, intact.ErrTransaction) {
		t.Errorf("closed transaction: %v", err)
	}
}
