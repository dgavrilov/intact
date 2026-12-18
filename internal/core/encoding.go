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
	case intact.UTF16LE, intact.UTF16BE:
		// Every UTF-16 code unit becomes at least one UTF-8 byte.
		if len(body)/2 > MaxDocumentBytes {
			return nil, errTooLarge()
		}
		var text []byte
		var err error
		if c.id == intact.UTF16LE {
			text, err = decodeUTF16(body, binary.LittleEndian)
		} else {
			text, err = decodeUTF16(body, binary.BigEndian)
		}
		if err == nil && len(text) > MaxDocumentBytes {
			return nil, errTooLarge()
		}
		return text, err
	}
	if page, ok := codePages[c.id]; ok {
		return page.decode(body)
	}
	if len(body) > MaxDocumentBytes {
		return nil, errTooLarge()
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
		return page.encode(text, reverseCodePages[c.id])
	}
	body := text
	switch c.id {
	case intact.UTF16LE:
		body = encodeUTF16(text, binary.LittleEndian)
	case intact.UTF16BE:
		body = encodeUTF16(text, binary.BigEndian)
	}
	// Without a BOM, leading bytes that match any BOM would read back as one,
	// for example U+FFFE in UTF-16LE gives the UTF-16BE mark.
	if c.marker == nil {
		for _, m := range markers {
			if len(m) > 0 && bytes.HasPrefix(body, m) {
				return nil, fmt.Errorf("%w: leading text reads as a byte order mark", intact.ErrEncoding)
			}
		}
	}
	return body, nil
}
