package ini_test

import (
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/ini"
)

func TestLeadingFEFFWithoutBOM(t *testing.T) {
	for _, tc := range []struct {
		name string
		enc  intact.Encoding
		src  string
	}{
		{"utf8", intact.UTF8, "key=value"},
		{"utf16le", intact.UTF16LE, "k\x00e\x00y\x00=\x00v\x00a\x00l\x00u\x00e\x00"},
		{"utf16be", intact.UTF16BE, "\x00k\x00e\x00y\x00=\x00v\x00a\x00l\x00u\x00e"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := []byte(tc.src)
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
