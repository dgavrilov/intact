package ini_test

import (
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
	"golang.org/x/text/encoding/unicode"
)

func TestLeadingFEFFWithoutBOM(t *testing.T) {
	le := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewEncoder()
	be := unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM).NewEncoder()
	for _, tc := range []struct {
		name string
		enc  intact.Encoding
		src  func(string) []byte
	}{
		{"utf8", intact.UTF8, func(s string) []byte { return []byte(s) }},
		{"utf16le", intact.UTF16LE, func(s string) []byte { b, _ := le.Bytes([]byte(s)); return b }},
		{"utf16be", intact.UTF16BE, func(s string) []byte { b, _ := be.Bytes([]byte(s)); return b }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.src("key=value")
			d, err := ini.Parse(src, intact.WithEncoding(tc.enc))
			must(t, err)
			if err = d.At("key").Rename("\uFEFFkey"); !errors.Is(err, intact.ErrEncoding) {
				t.Fatal(err)
			}
			exact(t, d, string(src))
			if d.At("\uFEFFkey").Exists() || d.Modified() {
				t.Fatal("rejected edit was published")
			}
		})
	}
}

func TestLeadingFEFFAfterBOM(t *testing.T) {
	d := parse(t, "\uFEFFkey=value")
	must(t, d.At("key").Rename("\uFEFFkey"))
	out, err := d.Bytes()
	must(t, err)
	back, err := ini.Parse(out)
	must(t, err)
	if !back.HasBOM() || !back.At("\uFEFFkey").Exists() {
		t.Fatalf("round trip lost the key: %q", out)
	}
}
