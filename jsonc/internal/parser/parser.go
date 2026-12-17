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

type parser struct {
	src    []byte
	pos    int
	strict bool
}

var errStrict = errors.New("strict JSON does not allow comments or trailing commas")

// Parse reads one value. Literals refer to src.
func Parse(src []byte, strict bool) (Value, error) {
	p := parser{src: src, strict: strict}
	var v Value
	err := p.extra()
	if err == nil {
		v, err = p.value()
	}
	if err == nil && p.pos < len(src) {
		err = newInvalidCharacterError(src[p.pos:], "after top-level value")
	}
	if err != nil {
		line, column := lineColumn(src, p.pos)
		return Value{}, fmt.Errorf("hujson: line %d, column %d: %w", line, column, err)
	}
	return v, nil
}

func (p *parser) extra() error {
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

func (p *parser) value() (Value, error) {
	if p.pos == len(p.src) {
		return Value{}, fmt.Errorf("parsing value: %w", io.ErrUnexpectedEOF)
	}
	v := Value{StartOffset: p.pos}
	var err error
	switch p.src[p.pos] {
	case '{':
		obj := new(Object)
		v.Value = obj
		err = p.collection('}', obj, nil)
	case '[':
		arr := new(Array)
		v.Value = arr
		err = p.collection(']', nil, arr)
	default:
		v.Value, p.pos, err = literal(p.pos, p.src)
	}
	if err != nil {
		return Value{}, err
	}
	v.EndOffset = p.pos
	return v, p.extra()
}

func (p *parser) name() (Value, error) {
	if p.src[p.pos] != '"' {
		return Value{}, newInvalidCharacterError(p.src[p.pos:], "at start of object name")
	}
	key, err := p.value()
	if err != nil {
		return Value{}, err
	}
	if p.pos == len(p.src) {
		return Value{}, fmt.Errorf("parsing object after name: %w", io.ErrUnexpectedEOF)
	}
	if p.src[p.pos] != ':' {
		return Value{}, newInvalidCharacterError(p.src[p.pos:], "after object name")
	}
	p.pos++
	return key, p.extra()
}

func (p *parser) collection(end byte, obj *Object, arr *Array) error {
	p.pos++
	for first := true; ; first = false {
		if err := p.extra(); err != nil {
			return err
		}
		if p.pos == len(p.src) {
			return fmt.Errorf("parsing value: %w", io.ErrUnexpectedEOF)
		}
		if p.src[p.pos] == end {
			if !first && p.strict {
				return errStrict
			}
			p.pos++
			return nil
		}
		more, err := p.entry(end, obj, arr)
		if err != nil || !more {
			return err
		}
	}
}

func (p *parser) entry(end byte, obj *Object, arr *Array) (bool, error) {
	var key Value
	if obj != nil {
		var err error
		key, err = p.name()
		if err != nil {
			return false, err
		}
	}
	v, err := p.value()
	if err != nil {
		return false, err
	}
	if p.pos == len(p.src) {
		return false, fmt.Errorf("parsing collection after value: %w", io.ErrUnexpectedEOF)
	}
	switch p.src[p.pos] {
	case ',':
		v.Comma = p.pos
	case end:
	default:
		return false, newInvalidCharacterError(p.src[p.pos:], "after collection value")
	}
	if obj != nil {
		obj.Members = append(obj.Members, member{key, v})
	} else {
		arr.Elements = append(arr.Elements, v)
	}
	p.pos++
	return v.Comma != 0, nil
}
