// Copyright (c) 2021 Tailscale Inc & AUTHORS All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package parser

// Value records a token or collection and its half-open byte range.
type Value struct {
	Value                  any // Literal, *Object, or *Array
	StartOffset, EndOffset int
	Comma                  int // zero if no comma follows the value
}

// Object keeps members in source order, including duplicate names.
type Object struct{ Members []member }

// Array holds the values between brackets.
type Array struct{ Elements []Value }
type member struct{ Name, Value Value }
