// Adapted from github.com/pelletier/go-toml/v2 v2.4.3.
// Modified for intact: expression parser subset without decoder bridge or comment nodes.
// From unstable/parser.go
// Copyright (c) 2021 - 2023 Thomas Pelletier
// SPDX-License-Identifier: MIT

package parser

import "fmt"

// ParserError describes a parse failure. Highlight aliases the input document.
type ParserError struct {
	Highlight []byte
	Message   string
	cause     error
}

// Error is the implementation of the error interface.
func (e *ParserError) Error() string {
	return e.Message
}

// Unwrap identifies resource limits separately from syntax errors.
func (e *ParserError) Unwrap() error {
	return e.cause
}

// NewParserError requires a subslice of the input with its capacity intact
// so that the caller can recover the byte offset, including at EOF.
func NewParserError(highlight []byte, format string, args ...any) error {
	return &ParserError{
		Highlight: highlight,
		Message:   fmt.Sprintf(format, args...),
	}
}
