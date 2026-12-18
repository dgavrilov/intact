package core

import (
	"unicode/utf8"

	"github.com/dgavrilov/intact"
)

type codePage []rune

var reverseCodePages = func() map[intact.Encoding]map[rune]byte {
	all := make(map[intact.Encoding]map[rune]byte, len(codePages))
	for id, page := range codePages {
		reverse := make(map[rune]byte, len(page))
		for i, r := range page {
			if r != 0 {
				reverse[r] = 0x80 + byte(i)
			}
		}
		all[id] = reverse
	}
	return all
}()

func (page codePage) rune(b byte) rune {
	if i := int(b - 0x80); b >= utf8.RuneSelf && i < len(page) {
		return page[i]
	}
	return rune(b)
}

// decode computes the exact size first, so an undefined byte or a document
// over the limit fails before the allocation.
func (page codePage) decode(src []byte) ([]byte, error) {
	size := 0
	for _, b := range src {
		r := page.rune(b)
		if r == 0 && b != 0 {
			return nil, intact.ErrEncoding
		}
		size += utf8.RuneLen(r)
	}
	if size > MaxDocumentBytes {
		return nil, errTooLarge()
	}
	out := make([]byte, 0, size)
	for _, b := range src {
		if b < utf8.RuneSelf {
			out = append(out, b)
		} else {
			out = utf8.AppendRune(out, page.rune(b))
		}
	}
	return out, nil
}

func (page codePage) encode(text []byte, reverse map[rune]byte) ([]byte, error) {
	out := make([]byte, 0, len(text))
	for len(text) > 0 {
		r, size := utf8.DecodeRune(text)
		text = text[size:]
		if r >= 0 && r <= 0xff && (r < utf8.RuneSelf || int(r)-0x80 >= len(page)) {
			out = append(out, byte(r))
			continue
		}
		b, ok := reverse[r]
		if !ok {
			return nil, intact.ErrEncoding
		}
		out = append(out, b)
	}
	return out, nil
}
