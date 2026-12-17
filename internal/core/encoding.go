package core

import (
	"bytes"
	"fmt"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

type charset struct {
	id     intact.Encoding
	marker []byte
	codec  encoding.Encoding
}

var markers = [...][]byte{intact.UTF8: {0xef, 0xbb, 0xbf}, intact.UTF16LE: {0xff, 0xfe}, intact.UTF16BE: {0xfe, 0xff}}

func selectEncoding(data []byte, opts []intact.Option) (charset, error) {
	var c charset
	for _, o := range opts {
		c.id = o.Encoding()
	}
	// A legacy code page has no BOM. Every leading byte is part of the text.
	if c.id == intact.Windows1251 {
		c.codec = charmap.Windows1251
		return c, nil
	}
	for _, id := range []intact.Encoding{intact.UTF8, intact.UTF16LE, intact.UTF16BE} {
		if bytes.HasPrefix(data, markers[id]) {
			if c.id != intact.Auto && c.id != id {
				return c, fmt.Errorf("%w: conflicting BOM", intact.ErrEncoding)
			}
			c.id = id
			c.marker = markers[id]
			break
		}
	}
	switch c.id {
	case intact.Auto, intact.UTF8:
		c.id = intact.UTF8
	case intact.UTF16LE:
		c.codec = unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)
	case intact.UTF16BE:
		c.codec = unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)
	default:
		return c, fmt.Errorf("%w: unknown encoding %d", intact.ErrEncoding, c.id)
	}
	return c, nil
}

func (c charset) decode(data []byte) ([]byte, error) {
	body := data[len(c.marker):]
	if c.codec == nil {
		if !utf8.Valid(body) {
			return nil, intact.ErrEncoding
		}
		return bytes.Clone(body), nil
	}
	text, err := c.codec.NewDecoder().Bytes(body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", intact.ErrEncoding, err)
	}
	// A decoder may silently substitute U+FFFD for malformed input.
	if bytes.ContainsRune(text, utf8.RuneError) {
		back, err := c.codec.NewEncoder().Bytes(text)
		if err != nil || !bytes.Equal(body, back) {
			return nil, intact.ErrEncoding
		}
	}
	return text, nil
}

func (c charset) encode(text []byte) ([]byte, error) {
	if !utf8.Valid(text) {
		return nil, intact.ErrEncoding
	}
	// In a Unicode source without a BOM, a leading U+FEFF reads back as a BOM.
	if c.marker == nil && c.id != intact.Windows1251 && bytes.HasPrefix(text, []byte("\uFEFF")) {
		return nil, fmt.Errorf("%w: leading U+FEFF reads as a byte order mark", intact.ErrEncoding)
	}
	if c.codec == nil {
		return text, nil
	}
	body, err := c.codec.NewEncoder().Bytes(text)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", intact.ErrEncoding, err)
	}
	return body, nil
}
