package core

import (
	"slices"
	"unicode/utf8"

	"github.com/dgavrilov/intact"
)

type codePage []rune

func (page codePage) decode(src []byte) ([]byte, error) {
	size := len(src)
	for _, b := range src {
		if b >= utf8.RuneSelf {
			size++
		}
	}
	out := make([]byte, 0, size)
	for _, b := range src {
		if b < utf8.RuneSelf {
			out = append(out, b)
			continue
		}
		r := rune(b)
		if i := int(b - 0x80); i < len(page) {
			r = page[i]
			if r == 0 {
				return nil, intact.ErrEncoding
			}
		}
		out = utf8.AppendRune(out, r)
	}
	return out, nil
}

func (page codePage) encode(text []byte) ([]byte, error) {
	out := make([]byte, 0, len(text))
	for len(text) > 0 {
		r, size := utf8.DecodeRune(text)
		text = text[size:]
		if r >= 0 && r <= 0xff && (r < utf8.RuneSelf || int(r)-0x80 >= len(page)) {
			out = append(out, byte(r))
			continue
		}
		i := slices.Index(page, r)
		if i < 0 || i >= 128 {
			return nil, intact.ErrEncoding
		}
		out = append(out, 0x80+byte(i))
	}
	return out, nil
}
