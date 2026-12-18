// Copyright (c) 2021 Tailscale Inc & AUTHORS All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package parser

// Token describes a value start. Collections carry only their opening bracket.
type Token struct {
	Literal Literal
	Start   int
	Kind    byte
}

// Key records the original spelling of an object member name.
type Key struct {
	Literal Literal
	Start   int
}
