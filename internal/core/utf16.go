package core

import (
	"encoding/binary"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
)

func decodeUTF16[Order binary.ByteOrder](src []byte, order Order) ([]byte, error) {
	if len(src)%2 != 0 {
		return nil, intact.ErrEncoding
	}
	out := make([]byte, 0, len(src))
	for len(src) > 0 {
		r := rune(order.Uint16(src))
		src = src[2:]
		if utf16.IsSurrogate(r) {
			if len(src) == 0 {
				return nil, intact.ErrEncoding
			}
			r = utf16.DecodeRune(r, rune(order.Uint16(src)))
			if r == utf8.RuneError {
				return nil, intact.ErrEncoding
			}
			src = src[2:]
		}
		out = utf8.AppendRune(out, r)
	}
	return out, nil
}

func encodeUTF16[Order binary.AppendByteOrder](text []byte, order Order) []byte {
	out := make([]byte, 0, 2*len(text))
	for len(text) > 0 {
		r, size := utf8.DecodeRune(text)
		text = text[size:]
		if r >= 0 && r <= 0xffff {
			out = order.AppendUint16(out, uint16(r))
		} else {
			hi, lo := utf16.EncodeRune(r)
			out = order.AppendUint16(out, uint16(hi)) //nolint:gosec // EncodeRune returns a 16-bit high surrogate.
			out = order.AppendUint16(out, uint16(lo)) //nolint:gosec // EncodeRune returns a 16-bit low surrogate.
		}
	}
	return out
}
