package core

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
)

type charset struct {
	id     intact.Encoding
	marker []byte
}

var markers = [...][]byte{intact.UTF8: {0xef, 0xbb, 0xbf}, intact.UTF16LE: {0xff, 0xfe}, intact.UTF16BE: {0xfe, 0xff}}

func selectEncoding(data []byte, opts []intact.Option) (charset, error) {
	var c charset
	for _, o := range opts {
		c.id = o.Encoding()
	}
	// A legacy code page has no BOM. Every leading byte is part of the text.
	if _, ok := codePages[c.id]; ok {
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
	case intact.UTF16LE, intact.UTF16BE:
	default:
		return c, fmt.Errorf("%w: unknown encoding %d", intact.ErrEncoding, c.id)
	}
	return c, nil
}

func (c charset) decode(data []byte) ([]byte, error) {
	body := data[len(c.marker):]
	switch c.id {
	case intact.UTF16LE:
		return decodeUTF16(body, binary.LittleEndian)
	case intact.UTF16BE:
		return decodeUTF16(body, binary.BigEndian)
	}
	if page, ok := codePages[c.id]; ok {
		return page.decode(body)
	}
	if !utf8.Valid(body) {
		return nil, intact.ErrEncoding
	}
	return bytes.Clone(body), nil
}

func (c charset) encode(text []byte) ([]byte, error) {
	if !utf8.Valid(text) {
		return nil, intact.ErrEncoding
	}
	if page, ok := codePages[c.id]; ok {
		return page.encode(text)
	}
	// In a Unicode source without a BOM, a leading U+FEFF reads back as a BOM.
	if c.marker == nil && bytes.HasPrefix(text, []byte("\uFEFF")) {
		return nil, fmt.Errorf("%w: leading U+FEFF reads as a byte order mark", intact.ErrEncoding)
	}
	switch c.id {
	case intact.UTF16LE:
		return encodeUTF16(text, binary.LittleEndian), nil
	case intact.UTF16BE:
		return encodeUTF16(text, binary.BigEndian), nil
	}
	return text, nil
}
