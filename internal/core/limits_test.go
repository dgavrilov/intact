package core

import (
	"bytes"
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
)

func TestDecodeSizeLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		id    intact.Encoding
		width int
	}{{intact.UTF8, 1}, {intact.UTF16LE, 2}, {intact.Windows1251, 1}} {
		src := bytes.Repeat([]byte{'a'}, (MaxDocumentBytes+1)*tc.width)
		if tc.width == 2 {
			for i := 1; i < len(src); i += 2 {
				src[i] = 0
			}
		}
		c := charset{id: tc.id}
		text, err := c.decode(src[:MaxDocumentBytes*tc.width])
		if err != nil || len(text) != MaxDocumentBytes {
			t.Fatalf("%d at limit: %d, %v", tc.id, len(text), err)
		}
		if _, err = c.decode(src); !errors.Is(err, intact.ErrUnsupported) {
			t.Fatalf("%d over limit: %v", tc.id, err)
		}
	}
	// One code page byte can become three UTF-8 bytes.
	c := charset{id: intact.Windows1251}
	if _, err := c.decode(bytes.Repeat([]byte{0x80 + 8}, MaxDocumentBytes/3+1)); !errors.Is(err, intact.ErrUnsupported) {
		t.Fatalf("expanded code page: %v", err)
	}
}

func TestEncodedByteOrderMark(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		id   intact.Encoding
		text string
	}{
		{intact.UTF8, "\uFEFFx"},
		{intact.UTF16LE, "\uFEFFx"},
		{intact.UTF16LE, "\uFFFEx"},
		{intact.UTF16BE, "\uFEFFx"},
		{intact.UTF16BE, "\uFFFEx"},
		{intact.UTF16LE, "\uBBEF\u00BFx"},
	} {
		c := charset{id: tc.id}
		if _, err := c.encode([]byte(tc.text)); !errors.Is(err, intact.ErrEncoding) {
			t.Errorf("%d %q: %v", tc.id, tc.text, err)
		}
		c.marker = markers[tc.id]
		if _, err := c.encode([]byte(tc.text)); err != nil {
			t.Errorf("%d %q after BOM: %v", tc.id, tc.text, err)
		}
	}
	if _, err := (charset{id: intact.Windows1251}).encode([]byte("п»ї")); err != nil {
		t.Fatalf("code page text: %v", err)
	}
}
