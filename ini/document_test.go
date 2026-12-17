package ini_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"
	"unicode/utf16"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
)

func parse(t *testing.T, src string) *ini.Document {
	t.Helper()
	d, e := ini.Parse([]byte(src))
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func exact(t *testing.T, d *ini.Document, want string) {
	t.Helper()
	out, e := d.Bytes()
	must(t, e)
	if string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}
func TestEdits(t *testing.T) {
	const text = "; detached\r\n\npath=C:\\dir\\\r\n[Editor.Tools]  ; section\r\n# first\r\n  size  :  '14'   ; px\ncolor=#fff\nurl=http://a/#b"
	d := parse(t, text)
	section := d.At("Editor.Tools")
	size := section.At("size")
	if v, e := size.AsString(); e != nil || v != "14" {
		t.Fatal(v, e)
	}
	if raw, e := size.Raw(); e != nil || string(raw) != "'14'" {
		t.Fatal(string(raw), e)
	}
	if v, e := d.At("path").AsString(); e != nil || v != "C:\\dir\\" {
		t.Fatal(v, e)
	}
	if e := size.Set(16); !errors.Is(e, intact.ErrTypeMismatch) {
		t.Fatal(e)
	}
	exact(t, d, text)
	c, e := size.Comments()
	must(t, e)
	if !slices.Equal(c.Head, []string{"first"}) || c.Line != "px" {
		t.Fatal(c)
	}
	must(t, size.SetHeadComment("font", "display"))
	must(t, size.SetLineComment("points"))
	must(t, size.Set("16"))
	must(t, size.Rename("height"))
	exact(t, d, "; detached\r\n\npath=C:\\dir\\\r\n[Editor.Tools]  ; section\r\n# font\r\n# display\r\n  height  :  '16'   ; points\ncolor=#fff\nurl=http://a/#b")
	must(t, section.At("height").Delete())
	exact(t, d, "; detached\r\n\npath=C:\\dir\\\r\n[Editor.Tools]  ; section\r\ncolor=#fff\nurl=http://a/#b")
	must(t, section.At("new").Set("a ; b"))
	got, e := section.At("new").AsString()
	if got != "a ; b" || e != nil {
		t.Fatal(got, e)
	}
	var keys []string
	for k := range section.Members() {
		keys = append(keys, k)
	}
	if !slices.Equal(keys, []string{"color", "url", "new"}) {
		t.Fatal(keys)
	}
}
func TestReplaceSection(t *testing.T) {
	d := parse(t, "[a]\nx  =  1 ; keep\ny=drop\n[b]\nx=2")
	must(t, d.At("a").Set(map[string]string{"x": "3", "z": "4"}))
	exact(t, d, "[a]\nx  =  3 ; keep\nz  =  4\n[b]\nx=2")
}
func TestFoot(t *testing.T) {
	d := parse(t, "[a]\nx=1\n\n# end")
	must(t, d.At("a").SetFootComment("final"))
	exact(t, d, "[a]\nx=1\n; final\n\n# end")
}
func TestSection(t *testing.T) {
	d := parse(t, "x=1\r\n\r\n; settings\r\n[app]\r\n  a : b\r\n\r\n[next]\r\ny=2")
	must(t, d.At("app", "c").Set("d"))
	must(t, d.At("app").Rename("first"))
	exact(t, d, "x=1\r\n\r\n; settings\r\n[first]\r\n  a : b\r\n  c : d\r\n\r\n[next]\r\ny=2")
	must(t, d.At("first").Delete())
	exact(t, d, "x=1\r\n\r\n\r\n[next]\r\ny=2")
}
func TestCreate(t *testing.T) {
	d, e := ini.New()
	must(t, e)
	must(t, d.At("app").Set(map[string]string{"z": "0", "a": "1"}))
	must(t, d.At("key").Set("root"))
	exact(t, d, "key=root\n[app]\na=1\nz=0")
}
func TestInvalid(t *testing.T) {
	for name, s := range map[string]string{"section": "[oops", "bare": "x", "duplicate": "x=1\nx=2", "conflict": "x=1\n[x]", "nul": "x=\x00"} {
		t.Run(name, func(t *testing.T) {
			if _, e := ini.Parse([]byte(s)); !errors.Is(e, intact.ErrSyntax) {
				t.Fatal(e)
			}
		})
	}
}
func TestEncodings(t *testing.T) {
	for _, tc := range []struct {
		name string
		enc  intact.Encoding
		bom  []byte
	}{
		{"utf8", intact.UTF8, nil}, {"utf8bom", intact.UTF8, []byte{239, 187, 191}}, {"le", intact.UTF16LE, nil}, {"lebom", intact.UTF16LE, []byte{255, 254}}, {"be", intact.UTF16BE, nil}, {"bebom", intact.UTF16BE, []byte{254, 255}}, {"cp", intact.Windows1251, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			encode := func(s string) []byte {
				out := []byte(s)
				var e error
				switch tc.enc {
				case intact.UTF16LE:
					out, e = binary.Append(nil, binary.LittleEndian, utf16.Encode([]rune(s)))
				case intact.UTF16BE:
					out, e = binary.Append(nil, binary.BigEndian, utf16.Encode([]rune(s)))
				case intact.Windows1251:
					switch s {
					case "; Привет\r\nx=да":
						out = []byte("; \xcf\xf0\xe8\xe2\xe5\xf2\r\nx=\xe4\xe0")
					case "; Привет\r\nx=нет":
						out = []byte("; \xcf\xf0\xe8\xe2\xe5\xf2\r\nx=\xed\xe5\xf2")
					default:
						t.Fatalf("missing Windows-1251 fixture for %q", s)
					}
				}
				must(t, e)
				return slices.Concat(tc.bom, out)
			}
			src := encode("; Привет\r\nx=да")
			opt := tc.enc
			if tc.bom != nil {
				opt = intact.Auto
			}
			d, e := ini.Parse(src, intact.WithEncoding(opt))
			must(t, e)
			if d.Encoding() != tc.enc || d.HasBOM() != (tc.bom != nil) {
				t.Fatal(d.Encoding(), d.HasBOM())
			}
			exact(t, d, string(src))
			must(t, d.At("x").Set("нет"))
			want := encode("; Привет\r\nx=нет")
			exact(t, d, string(want))
			if tc.enc == intact.Windows1251 {
				if e = d.At("x").Set("\U0001f30d"); !errors.Is(e, intact.ErrEncoding) {
					t.Fatal(e)
				}
				exact(t, d, string(want))
			}
		})
	}
}
func TestBadEncoding(t *testing.T) {
	for name, b := range map[string][]byte{"odd": {255, 254, 5}, "surrogate": {255, 254, 0, 216}, "invalid": {255}, "wrong": {254, 255, 0, 65}} {
		t.Run(name, func(t *testing.T) {
			enc := intact.Auto
			if name == "wrong" {
				enc = intact.UTF16LE
			}
			if _, e := ini.Parse(b, intact.WithEncoding(enc)); !errors.Is(e, intact.ErrEncoding) {
				t.Fatal(e)
			}
		})
	}
}
func TestTransaction(t *testing.T) {
	d := parse(t, "a=1")
	stop := errors.New("cancel")
	err := d.Edit(func(n ini.Node) error { must(t, n.At("a").Set("2")); return stop })
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	exact(t, d, "a=1")
	err = d.Edit(func(ini.Node) error { return d.Edit(func(ini.Node) error { return nil }) })
	if err == nil {
		t.Fatal("nested commit")
	}
	exact(t, d, "a=1")
	must(t, d.At("a").Set("2"))
	must(t, d.At("a").Set("1"))
	if d.Modified() {
		t.Fatal("not restored")
	}
	var dst map[string]string
	must(t, d.At().Decode(&dst))
	if dst["a"] != "1" {
		t.Fatal(dst)
	}
	out, e := d.Bytes()
	must(t, e)
	if !bytes.Equal(out, []byte("a=1")) {
		t.Fatal(out)
	}
}
