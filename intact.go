// Package intact defines shared options and types for lossless document editors.
package intact

import "errors"

// Kind identifies a value without converting it to text.
type Kind uint8

// Kinds of values. Missing marks an unresolved path; Null is an explicit null literal.
const (
	Missing Kind = iota
	Null
	Bool
	Integer
	Float
	String
	Array
	Object
	Date
	Time
	DateTime
)

// Comments holds comment bodies without their syntax markers.
type Comments struct {
	Head []string
	Line string
	Foot []string
}

// Encoding identifies the character encoding, independently of any BOM.
type Encoding uint8

// Supported encodings. Auto detects a BOM and otherwise selects UTF8.
const (
	Auto Encoding = iota
	UTF8
	UTF16LE
	UTF16BE
	Windows1251
	Windows1252
	Latin1 // ISO-8859-1
	CP866
	KOI8R
)

// Option configures parsing or creation of a document.
type Option struct{ encoding Encoding }

// WithEncoding selects a character encoding. Auto detects a BOM and otherwise uses UTF-8.
func WithEncoding(enc Encoding) Option { return Option{encoding: enc} }

// Encoding returns the requested encoding.
func (o Option) Encoding() Encoding { return o.encoding }

// Match errors with errors.Is. A format can attach location and operation details.
var (
	ErrNotFound      = errors.New("not found")
	ErrInvalidPath   = errors.New("invalid path")
	ErrTypeMismatch  = errors.New("type mismatch")
	ErrOutOfRange    = errors.New("value out of range")
	ErrAlreadyExists = errors.New("already exists")
	ErrUnsupported   = errors.New("unsupported operation")
	ErrEncoding      = errors.New("encoding error")
	ErrSyntax        = errors.New("syntax error")
	ErrTransaction   = errors.New("invalid transaction state")
)
