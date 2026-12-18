// Copyright (c) 2021 Tailscale Inc & AUTHORS All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package parser

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

// Reader visits one value at a time without retaining a syntax tree.
type Reader struct {
	src    []byte
	pos    int
	strict bool
}

var errStrict = errors.New("strict JSON does not allow comments or trailing commas")

// New reads a decoded UTF-8 document without copying it.
func New(src []byte, strict bool) Reader {
	return Reader{src: src, strict: strict}
}

// Position returns the first unconsumed byte.
func (p *Reader) Position() int { return p.pos }

func (p *Reader) extra() error {
	for {
		p.pos += consumeWhitespace(p.src[p.pos:])
		rest := p.src[p.pos:]
		n := consumeComment(rest)
		switch {
		case n == 0:
			return nil
		case n < 0:
			return fmt.Errorf("parsing comment: %w", io.ErrUnexpectedEOF)
		case p.strict:
			return errStrict
		case !utf8.Valid(rest[:n]):
			return errors.New("invalid UTF-8 in comment")
		}
		if bytes.HasPrefix(rest, lineCommentStart) {
			if i := indexLineSeparator(rest[:n]); i >= 0 {
				p.pos += i
				return newInvalidCharacterError(rest[i:], "in line comment")
			}
		}
		p.pos += n
	}
}

// Read consumes a scalar or the opening bracket of a collection.
func (p *Reader) Read() (Token, error) {
	if err := p.extra(); err != nil {
		return Token{}, err
	}
	if p.pos == len(p.src) {
		return Token{}, fmt.Errorf("parsing value: %w", io.ErrUnexpectedEOF)
	}
	t := Token{Start: p.pos, Kind: p.src[p.pos]}
	if t.Kind == '{' || t.Kind == '[' {
		p.pos++
		return t, nil
	}
	var err error
	t.Literal, p.pos, err = literal(p.pos, p.src)
	return t, err
}

// Next skips the separator and trivia, stopping at a child or the closing
// bracket. A zero comma means the preceding child had no separator.
func (p *Reader) Next(closeByte byte, first bool) (comma int, done bool, err error) {
	if err = p.extra(); err != nil {
		return 0, false, err
	}
	if !first && p.pos < len(p.src) && p.src[p.pos] == ',' {
		comma = p.pos
		p.pos++
		if err = p.extra(); err != nil {
			return 0, false, err
		}
	}
	if p.pos == len(p.src) {
		return 0, false, fmt.Errorf("parsing collection: %w", io.ErrUnexpectedEOF)
	}
	if p.src[p.pos] == closeByte {
		if comma != 0 && p.strict {
			p.pos = comma
			return 0, false, errStrict
		}
		return comma, true, nil
	}
	if !first && comma == 0 {
		return 0, false, newInvalidCharacterError(p.src[p.pos:], "after collection value")
	}
	return comma, false, nil
}

// Close consumes the bracket identified by Next.
func (p *Reader) Close() { p.pos++ }

// Name consumes a quoted name and its colon.
func (p *Reader) Name() (Key, error) {
	if p.src[p.pos] != '"' {
		return Key{}, newInvalidCharacterError(p.src[p.pos:], "at start of object name")
	}
	key := Key{Start: p.pos}
	var err error
	key.Literal, p.pos, err = literal(p.pos, p.src)
	if err != nil {
		return Key{}, err
	}
	if err = p.extra(); err != nil {
		return Key{}, err
	}
	if p.pos == len(p.src) {
		return Key{}, fmt.Errorf("parsing object after name: %w", io.ErrUnexpectedEOF)
	}
	if p.src[p.pos] != ':' {
		return Key{}, newInvalidCharacterError(p.src[p.pos:], "after object name")
	}
	p.pos++
	return key, nil
}

// Finish rejects additional top-level values.
func (p *Reader) Finish() error {
	if err := p.extra(); err != nil {
		return err
	}
	if p.pos < len(p.src) {
		return newInvalidCharacterError(p.src[p.pos:], "after top-level value")
	}
	return nil
}
