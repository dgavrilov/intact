package core

import (
	"bytes"
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
)

func TestUTF16Surrogates(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		id      intact.Encoding
		valid   string
		invalid []string
	}{
		{intact.UTF16LE, "\xfd\xff\x3c\xd8\x0d\xdf", []string{"x", "\x00\xdc", "\x00\xd8", "\x00\xd8A\x00"}},
		{intact.UTF16BE, "\xff\xfd\xd8\x3c\xdf\x0d", []string{"x", "\xdc\x00", "\xd8\x00", "\xd8\x00\x00A"}},
	} {
		c := charset{id: tc.id}
		text, err := c.decode([]byte(tc.valid))
		if err != nil || string(text) != "\ufffd\U0001f30d" {
			t.Fatalf("%d: decoded %q: %v", tc.id, text, err)
		}
		out, err := c.encode(text)
		if err != nil || string(out) != tc.valid {
			t.Fatalf("%d: encoded %x: %v", tc.id, out, err)
		}
		for _, bad := range tc.invalid {
			if _, err := c.decode([]byte(bad)); !errors.Is(err, intact.ErrEncoding) {
				t.Errorf("%d: %x: %v", tc.id, bad, err)
			}
		}
	}
}

func TestSingleByteRoundTrip(t *testing.T) {
	t.Parallel()
	for id, undefined := range map[intact.Encoding][]byte{
		intact.Windows1251: {0x98},
		intact.Windows1252: {0x81, 0x8d, 0x8f, 0x90, 0x9d},
		intact.Latin1:      nil,
		intact.CP866:       nil,
		intact.KOI8R:       nil,
	} {
		c := charset{id: id}
		for i := range 256 {
			src := []byte{byte(i)}
			text, err := c.decode(src)
			if bytes.IndexByte(undefined, src[0]) >= 0 {
				if !errors.Is(err, intact.ErrEncoding) {
					t.Fatalf("undefined byte: %v", err)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%x: %v", src, err)
			}
			out, err := c.encode(text)
			if err != nil || !bytes.Equal(out, src) {
				t.Fatalf("%x -> %q -> %x: %v", src, text, out, err)
			}
		}
	}
}

func TestSingleByteMappings(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		id          intact.Encoding
		input, want string
	}{
		{intact.Latin1, "\x80\x81\x9f\xff", "\u0080\u0081\u009fÿ"},
		{intact.Windows1252, "\x80\x82\x9f\xff", "€‚Ÿÿ"},
		{intact.CP866, "\x80\xb0\xe0\xfc", "А░р№"},
		{intact.KOI8R, "\x80\xa3\xc0\xff", "─ёюЪ"},
	} {
		got, err := (charset{id: tc.id}).decode([]byte(tc.input))
		if err != nil || string(got) != tc.want {
			t.Errorf("%d: got %q: %v", tc.id, got, err)
		}
	}
	out, err := (charset{id: intact.Windows1251}).encode([]byte("Ђ€Ё№їАя"))
	if err != nil || string(out) != "\x80\x88\xa8\xb9\xbf\xc0\xff" {
		t.Fatalf("encoded %x: %v", out, err)
	}
}
