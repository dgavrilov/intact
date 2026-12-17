package core_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

func TestReconcileMapping(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		src    string
		fields map[string]any
		want   string
		log    []string
	}{
		{
			name:   "object add delete keep",
			src:    `{"b":1,"c":2,"d":3}`,
			fields: map[string]any{"b": 1, "a": "x", "e": true, "d": 3},
			want:   `{"b":1,"d":3,"a":"x","e":true}`,
			log:    []string{"set [a]", "set [e]", "delete [c]"},
		},
		{
			name:   "nested object",
			src:    `{"o":{"x":1,"y":2}}`,
			fields: map[string]any{"o": map[string]any{"x": 1, "y": 3}},
			want:   `{"o":{"x":1,"y":3}}`,
			log:    []string{"set [o y]"},
		},
		{
			name:   "array grow",
			src:    `{"a":[1,2]}`,
			fields: map[string]any{"a": []any{1, 5, 3}},
			want:   `{"a":[1,5,3]}`,
			log:    []string{"set [a 1]", "insert [a]"},
		},
		{
			name:   "array shrink",
			src:    `{"a":[1,2,3]}`,
			fields: map[string]any{"a": []any{1}},
			want:   `{"a":[1]}`,
			log:    []string{"delete [a 2]", "delete [a 1]"},
		},
		{
			name:   "array replace",
			src:    `{"a":[1,2]}`,
			fields: map[string]any{"a": map[string]any{"k": 1}},
			want:   `{"a":{"k":1}}`,
			log:    []string{"set [a]"},
		},
		{
			name:   "nested array elements",
			src:    `{"a":[{"k":1},[2]]}`,
			fields: map[string]any{"a": []any{map[string]any{"k": 2}, []any{2, 3}}},
			want:   `{"a":[{"k":2},[2,3]]}`,
			log:    []string{"set [a 0 k]", "insert [a 1]"},
		},
		{
			name:   "scalar change",
			src:    `{"s":"a","n":1}`,
			fields: map[string]any{"s": "b", "n": 1},
			want:   `{"s":"b","n":1}`,
			log:    []string{"set [s]"},
		},
		{
			name:   "object to scalar",
			src:    `{"o":{"x":1}}`,
			fields: map[string]any{"o": "s"},
			want:   `{"o":"s"}`,
			log:    []string{"set [o]"},
		},
		{
			name:   "scalar to object",
			src:    `{"o":1}`,
			fields: map[string]any{"o": map[string]any{"x": 1}},
			want:   `{"o":{"x":1}}`,
			log:    []string{"set [o]"},
		},
		{
			name:   "no change",
			src:    `{"o":{"x":[1,"a",true,null,1.5]}}`,
			fields: map[string]any{"o": map[string]any{"x": []any{1, "a", true, nil, 1.5}}},
			want:   `{"o":{"x":[1,"a",true,null,1.5]}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var log []string
			b := jsonBackend{log: &log}
			root, err := b.Parse([]byte(tt.src))
			if err != nil {
				t.Fatal(err)
			}
			log = nil
			got, err := core.ReconcileMapping(b, []byte(tt.src), root, tt.fields)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
			if !slices.Equal(log, tt.log) {
				t.Errorf("log %q, want %q", log, tt.log)
			}
		})
	}
}

func TestReconcileMappingErrors(t *testing.T) {
	t.Parallel()
	bad := make(chan int)
	tests := []struct {
		name   string
		src    string
		fields map[string]any
		want   error
	}{
		{"add", `{}`, map[string]any{"a": bad}, intact.ErrUnsupported},
		{"keep", `{"a":1}`, map[string]any{"a": bad}, intact.ErrUnsupported},
		{"element", `{"a":[1]}`, map[string]any{"a": []any{bad}}, intact.ErrUnsupported},
		{"append", `{"a":[]}`, map[string]any{"a": []any{bad}}, intact.ErrUnsupported},
		{"overflow", `{"a":1}`, map[string]any{"a": uint64(1) << 63}, intact.ErrOutOfRange},
		{"nested", `{"a":{"b":1}}`, map[string]any{"a": map[string]any{"b": bad}}, intact.ErrUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := jsonBackend{}
			root, err := b.Parse([]byte(tt.src))
			if err != nil {
				t.Fatal(err)
			}
			got, err := core.ReconcileMapping(b, []byte(tt.src), root, tt.fields)
			if !errors.Is(err, tt.want) || got != nil {
				t.Fatalf("got %q, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestReconcileMappingRejectedDelete(t *testing.T) {
	t.Parallel()
	src := []byte(`{"a":[1,2]}`)
	b := failDelete{}
	root, err := b.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, fields := range []map[string]any{{}, {"a": []any{1}}} {
		if _, err = core.ReconcileMapping(b, src, root, fields); !errors.Is(err, intact.ErrUnsupported) {
			t.Fatalf("%v: %v", fields, err)
		}
	}
}

type failDelete struct{ jsonBackend }

func (b failDelete) Apply(text []byte, root *core.Item, c core.Change) ([]byte, error) {
	if c.Op == core.OpDelete {
		return nil, intact.ErrUnsupported
	}
	return b.jsonBackend.Apply(text, root, c)
}
