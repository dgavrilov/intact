package intact_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc"
	"github.com/dgavrilov/intact/toml"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestErrorPathsAreUnambiguous(t *testing.T) {
	t.Parallel()
	d, err := jsonc.Parse([]byte(`{"a b": [1], "0": 2}`))
	must(t, err)
	for _, tc := range []struct {
		path []any
		want string
	}{
		{[]any{"a", "b"}, `["a"]["b"]`},
		{[]any{"a b", 3}, `["a b"][3]`},
		{[]any{"0", "x"}, `["0"]["x"]`},
	} {
		_, err := d.At(tc.path...).Value()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: got %v, want %s", tc.path, err, tc.want)
		}
	}
}

func TestWideObjectReadsFollowEdits(t *testing.T) {
	t.Parallel()
	var src strings.Builder
	src.WriteString("{")
	for i := range 200 {
		if i > 0 {
			src.WriteString(",")
		}
		fmt.Fprintf(&src, `"k%d": %d`, i, i)
	}
	src.WriteString("}")
	d, err := jsonc.Parse([]byte(src.String()))
	must(t, err)
	read := func(key string) int64 {
		t.Helper()
		v, readErr := d.At(key).AsInt()
		must(t, readErr)
		return v
	}
	for key, n := range d.At().Members() {
		if v, readErr := n.AsInt(); readErr != nil || fmt.Sprintf("k%d", v) != key {
			t.Fatalf("%s: %d, %v", key, v, readErr)
		}
	}
	must(t, d.At("k150").Set(-1))
	must(t, d.At("k150").Rename("moved"))
	if read("moved") != -1 || d.At("k150").Exists() || read("k199") != 199 {
		t.Fatal("index survived an edit")
	}
	err = d.Edit(func(root jsonc.Node) error {
		must(t, root.At("k1").Set(10))
		if v, readErr := root.At("k1").AsInt(); readErr != nil || v != 10 {
			t.Fatalf("transaction read %d, %v", v, readErr)
		}
		return errors.New("rollback")
	})
	if err == nil || read("k1") != 1 {
		t.Fatalf("rollback: %v", err)
	}
}

func TestTOMLRootReplacementBatch(t *testing.T) {
	t.Parallel()
	const src = "# head\ntitle = 'old' # keep\nn = 1\n\n[s] # section\nlist = [1, 2]\nt = 07:00:00\n[[r]]\nx = \"a\"\n"
	d, err := toml.Parse([]byte(src))
	must(t, err)
	v, err := d.At().Value()
	must(t, err)
	root := v.(map[string]any)
	root["title"], root["n"] = "new", int64(2)
	s := root["s"].(map[string]any)
	s["list"] = []any{int64(1), int64(3)}
	root["r"].([]any)[0].(map[string]any)["x"] = "b"
	must(t, d.At().Set(root))
	out, err := d.Bytes()
	must(t, err)
	const want = "# head\ntitle = 'new' # keep\nn = 2\n\n[s] # section\nlist = [1, 3]\nt = 07:00:00\n[[r]]\nx = \"b\"\n"
	if string(out) != want {
		t.Fatalf("got %q", out)
	}
	root["n"] = nil
	if err := d.At().Set(root); !errors.Is(err, intact.ErrUnsupported) {
		t.Fatalf("null leaf: %v", err)
	}
}
