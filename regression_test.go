package intact_test

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
	"github.com/dgavrilov/intact/jsonc"
	"github.com/dgavrilov/intact/toml"
)

func text(t *testing.T, d interface{ Bytes() ([]byte, error) }) string {
	t.Helper()
	out, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func value(t *testing.T, n interface{ Value() (any, error) }) any {
	t.Helper()
	v, err := n.Value()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTOMLRootSetKeepsLayout(t *testing.T) {
	d, err := toml.Parse([]byte("# keep\na  =  1 # c\nb = 2\n\n[t]\nx = 'y'\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"a": int64(1), "c": int64(3), "t": map[string]any{"x": "y"}}
	if err := d.At().Set(want); err != nil {
		t.Fatal(err)
	}
	got := text(t, d)
	if !strings.HasPrefix(got, "# keep\na  =  1 # c\n") || !strings.Contains(got, "[t]\nx = 'y'\n") {
		t.Fatalf("layout lost: %q", got)
	}
	if v := value(t, d.At()); !reflect.DeepEqual(v, want) {
		t.Fatalf("got %#v", v)
	}
}

func TestJSONCAmbiguousCommentSurvives(t *testing.T) {
	d, err := jsonc.Parse([]byte(`{"a": 1, /* about b */ "b": 2}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.At("a").Delete(); err != nil {
		t.Fatal(err)
	}
	if got := text(t, d); !strings.Contains(got, "/* about b */") {
		t.Fatalf("comment lost: %q", got)
	}
	if v := value(t, d.At()); !reflect.DeepEqual(v, map[string]any{"b": int64(2)}) {
		t.Fatalf("got %#v", v)
	}
}

func TestTOMLDeleteDottedInlineGroup(t *testing.T) {
	for _, src := range []string{"t = {a.x = 1, a.y = 2, z = 3}\n", "t = {z = 3, a.x = 1, a.y = 2}\n"} {
		d, err := toml.Parse([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if err := d.At("t", "a").Delete(); err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		if v := value(t, d.At("t")); !reflect.DeepEqual(v, map[string]any{"z": int64(3)}) {
			t.Fatalf("%q: got %#v in %q", src, v, text(t, d))
		}
	}
}

func TestAppendKeepsFooterOwnership(t *testing.T) {
	t.Run("toml", func(t *testing.T) {
		d, err := toml.Parse([]byte("x = 1\n# trailing\n"))
		if err != nil {
			t.Fatal(err)
		}
		if err = d.At("y").Set(2); err != nil {
			t.Fatal(err)
		}
		c, err := d.At("y").Comments()
		if err != nil || len(c.Head) != 0 {
			t.Fatalf("new key took a comment: %#v %v in %q", c, err, text(t, d))
		}
	})
	t.Run("ini", func(t *testing.T) {
		d, err := ini.Parse([]byte("[a]\nx=1\n; end"))
		if err != nil {
			t.Fatal(err)
		}
		if err = d.At("b").Set(map[string]string{}); err != nil {
			t.Fatal(err)
		}
		if got := text(t, d); got != "[a]\nx=1\n; end\n\n[b]" {
			t.Fatalf("got %q", got)
		}
		c, err := d.At("b").Comments()
		if err != nil || len(c.Head) != 0 {
			t.Fatalf("section took a comment: %#v %v", c, err)
		}
	})
}

func TestFloatIdentity(t *testing.T) {
	d, err := toml.Parse([]byte("n = nan\nz = 0.0\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.At("n").Set(math.NaN()); err != nil || d.Modified() {
		t.Fatalf("NaN no-op: %v %q", err, text(t, d))
	}
	if err := d.At("z").Set(math.Copysign(0, -1)); err != nil || !d.Modified() {
		t.Fatalf("signed zero ignored: %v", err)
	}
	if v, _ := d.At("z").AsFloat(); !math.Signbit(v) {
		t.Fatalf("got %q", text(t, d))
	}
}

func TestSingleByteEncodings(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		id         intact.Encoding
		key, value string
		encoded    byte
	}{
		{intact.Windows1251, "п»ї", "Ё", 0xa8},
		{intact.Windows1252, "ï»¿", "€", 0x80},
		{intact.Latin1, "ï»¿", "é", 0xe9},
		{intact.CP866, "я╗┐", "Ё", 0xf0},
		{intact.KOI8R, "О╩©", "Ё", 0xb3},
	} {
		src := []byte{0xef, 0xbb, 0xbf, '=', '1'}
		d, err := ini.Parse(src, intact.WithEncoding(tc.id))
		if err != nil {
			t.Fatal(err)
		}
		if d.HasBOM() || d.Encoding() != tc.id || text(t, d) != string(src) {
			t.Fatalf("bom=%v enc=%v", d.HasBOM(), d.Encoding())
		}
		n := d.At(tc.key)
		if v, err := n.AsString(); err != nil || v != "1" {
			t.Fatal(v, err)
		}
		if err := n.Set(tc.value); err != nil {
			t.Fatal(err)
		}
		want := "\xef\xbb\xbf=" + string([]byte{tc.encoded})
		if got := text(t, d); got != want {
			t.Fatalf("%d: got %x, want %x", tc.id, got, want)
		}
		if err := n.Set("\U0001f30d"); !errors.Is(err, intact.ErrEncoding) || text(t, d) != want {
			t.Fatalf("%d: failed edit: %v", tc.id, err)
		}
	}
}

func TestDeleteLastLineKeepsFinalNewline(t *testing.T) {
	for src, want := range map[string]string{"a=1\nb=2": "a=1", "a=1\r\nb=2\r\n": "a=1\r\n", "a=1\nb=2\n": "a=1\n"} {
		d, err := ini.Parse([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if err := d.At("b").Delete(); err != nil {
			t.Fatal(err)
		}
		if got := text(t, d); got != want {
			t.Fatalf("%q: got %q, want %q", src, got, want)
		}
	}
}

func TestJSONOutOfRangeNumbers(t *testing.T) {
	src := `{"big": 123456789012345678901234567890, "huge": 1e400, "x": 1}`
	d, err := jsonc.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.At("big").AsInt(); !errors.Is(err, intact.ErrOutOfRange) {
		t.Fatal(err)
	}
	if _, err := d.At("huge").AsFloat(); !errors.Is(err, intact.ErrOutOfRange) {
		t.Fatal(err)
	}
	if err := d.At("x").Set(2); err != nil {
		t.Fatal(err)
	}
	if got := text(t, d); got != strings.Replace(src, `"x": 1`, `"x": 2`, 1) {
		t.Fatalf("got %q", got)
	}
}
