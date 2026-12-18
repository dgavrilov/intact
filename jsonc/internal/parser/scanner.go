// Copyright (c) 2021 Tailscale Inc & AUTHORS All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package parser

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"unicode"
	"unicode/utf8"
)

func unicodeEscape(b []byte) (uint64, bool) {
	if len(b) < 6 || b[0] != '\\' || b[1] != 'u' {
		return 0, false
	}
	code, err := strconv.ParseUint(string(b[2:6]), 16, 16)
	return code, err == nil
}

func scanEscape(b []byte, i int) (int, error) {
	if i+1 == len(b) {
		return len(b), io.ErrUnexpectedEOF
	}
	if bytes.IndexByte([]byte(`"\/bfnrt`), b[i+1]) >= 0 {
		return i + 1, nil
	}
	code, ok := unicodeEscape(b[i:])
	if !ok {
		return i + 1, errors.New("invalid string escape")
	}
	if code < 0xd800 || code > 0xdfff {
		return i + 5, nil
	}
	low, valid := unicodeEscape(b[i+6:])
	if code >= 0xdc00 || !valid || low < 0xdc00 || low > 0xdfff {
		return i, errors.New("unpaired Unicode surrogate")
	}
	return i + 11, nil
}

func scanString(start int, b []byte) (Literal, int, error) {
	for i := start + 1; i < len(b); i++ {
		switch {
		case b[i] == '"':
			return Literal(b[start : i+1 : i+1]), i + 1, nil
		case b[i] < ' ':
			return nil, i, errors.New("control character in string")
		case b[i] == '\\':
			var err error
			i, err = scanEscape(b, i)
			if err != nil {
				return nil, i, err
			}
		}
	}
	return nil, len(b), fmt.Errorf("parsing string: %w", io.ErrUnexpectedEOF)
}

func literal(n int, b []byte) (Literal, int, error) {
	switch b[n] {
	case '"':
		return scanString(n, b)
	default:
		n0 := n
		for len(b) > n && (b[n] == '-' || b[n] == '+' || b[n] == '.' ||
			('a' <= b[n] && b[n] <= 'z') ||
			('A' <= b[n] && b[n] <= 'Z') ||
			('0' <= b[n] && b[n] <= '9')) {
			n++
		}
		switch lit := Literal(b[n0:n:n]); {
		case len(lit) == 0:
			return nil, n0, newInvalidCharacterError(b[n0:], "at start of value")
		case json.Valid(lit):
			return lit, n, nil
		case bytes.IndexByte([]byte("+-.0123456789"), lit[0]) >= 0:
			return nil, n0, errors.New("invalid number")
		default:
			return nil, n0, errors.New("invalid JSON literal")
		}
	}
}

var (
	lineCommentStart  = []byte("//")
	lineCommentEnd    = []byte("\n")
	blockCommentStart = []byte("/*")
	blockCommentEnd   = []byte("*/")
)

func consumeWhitespace(b []byte) (n int) {
	for len(b) > n && (b[n] == ' ' || b[n] == '\t' || b[n] == '\r' || b[n] == '\n') {
		n++
	}
	return n
}

func indexLineSeparator(b []byte) int {
	i := bytes.IndexRune(b, '\u2028')
	j := bytes.IndexRune(b, '\u2029')
	if i < 0 || (j >= 0 && j < i) {
		return j
	}
	return i
}

// consumeComment consumes a line or block comment start in b.
// It returns the length of the comment if valid, otherwise
// it returns 0 if it is not a comment and -1 if it is invalid.
func consumeComment(b []byte) (n int) {
	var start, end []byte
	switch {
	case bytes.HasPrefix(b, lineCommentStart):
		start, end = lineCommentStart, lineCommentEnd
	case bytes.HasPrefix(b, blockCommentStart):
		start, end = blockCommentStart, blockCommentEnd
	default:
		return 0
	}
	i := bytes.Index(b[len(start):], end)
	if i < 0 {
		if bytes.Equal(start, lineCommentStart) {
			return len(b)
		}
		return -1
	}
	return len(start) + i + len(end)
}

func newInvalidCharacterError(prefix []byte, where string) error {
	var what string
	r, n := utf8.DecodeRune(prefix)
	switch {
	case r == utf8.RuneError && n == 1:
		what = fmt.Sprintf(`'\x%02x'`, prefix[0])
	case unicode.IsPrint(r):
		what = fmt.Sprintf(`%q`, r)
	case r <= '\uffff':
		what = fmt.Sprintf(`'\u%04x'`, r)
	default:
		what = fmt.Sprintf(`'\U%08x'`, r)
	}
	return errors.New("invalid character " + what + " " + where)
}
