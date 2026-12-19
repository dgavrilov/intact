package intact_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
	"github.com/dgavrilov/intact/jsonc"
	"github.com/dgavrilov/intact/yaml"
)

func TestRepeatedKeys(t *testing.T) {
	t.Parallel()
	t.Run("ini", func(t *testing.T) {
		t.Parallel()
		checkRepeatedKeys(t, ini.Parse, "[s]\nk=1\nx=a\nk=2 ; second\ny=b\nk=3\n",
			[]any{"s"}, map[string]any{"k": "3", "x": "a", "y": "b"}, []string{"x", "y", "k"},
			"[s]\nx=a\ny=b\n")
	})
	t.Run("jsonc", func(t *testing.T) {
		t.Parallel()
		checkRepeatedKeys(t, jsonc.Parse, "{\"s\": {\n  \"k\": 1,\n  \"x\": \"a\",\n  \"k\": 2,\n  \"y\": \"b\",\n  \"k\": {\"z\": 3}\n}}\n",
			[]any{"s"}, map[string]any{"k": map[string]any{"z": int64(3)}, "x": "a", "y": "b"}, []string{"x", "y", "k"},
			"{\"s\": {\n  \"x\": \"a\",\n  \"y\": \"b\"\n}}\n")
	})
}

func checkRepeatedKeys[D document[N], N node[N]](t *testing.T, parse parser[D], src string, at []any, value map[string]any, members []string, deleted string) {
	t.Helper()
	d, err := parse([]byte(src))
	must(t, err)
	obj := d.At(at...)
	got, err := obj.Value()
	must(t, err)
	if !reflect.DeepEqual(got, value) {
		t.Fatalf("value: got %v", got)
	}
	var keys []string
	for k := range obj.Members() {
		keys = append(keys, k)
	}
	if n, err := obj.Len(); err != nil || n != len(members) || !slices.Equal(keys, members) {
		t.Fatalf("members: got %v, len %d, %v", keys, n, err)
	}
	k := obj.At("k")
	edits := map[string]error{
		"set":    k.Set("9"),
		"rename": k.Rename("n"),
		"parent": obj.Set(map[string]any{"x": "a"}),
	}
	if _, ok := value["k"].(map[string]any); ok {
		edits["inner"] = k.At("z").Set("9")
	}
	for name, edit := range edits {
		if !errors.Is(edit, intact.ErrUnsupported) {
			t.Errorf("%s: got %v", name, edit)
		}
	}
	if b, _ := d.Bytes(); string(b) != src {
		t.Fatalf("rejected edits changed the document: %q", b)
	}
	must(t, d.Edit(func(root N) error { return root.At(append(slices.Clone(at), "k")...).Delete() }))
	if b, _ := d.Bytes(); string(b) != deleted {
		t.Fatalf("delete: got %q", b)
	}
}

func TestYAMLDocuments(t *testing.T) {
	t.Parallel()
	for src, want := range map[string]int{
		"":                          0,
		"# only a comment\n":        0,
		"a: 1\n":                    1,
		"---\na: 1\n...\n":          1,
		"---\nname: x\n---\n\ntext": 2,
		"a: 1\n---\nb: 2\n---\n":    3,
	} {
		d, err := yaml.Parse([]byte(src))
		must(t, err)
		if got := d.Documents(); got != want {
			t.Errorf("%q: got %d, want %d", src, got, want)
		}
	}
	var zero yaml.Document
	if zero.Documents() != 0 {
		t.Error("zero document")
	}
}
