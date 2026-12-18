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
	// ErrNotFound: the path or its parent does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalidPath: a path step is not a string or int, or the key is invalid.
	ErrInvalidPath = errors.New("invalid path")
	// ErrTypeMismatch: wrong kind for the operation or the typed read.
	ErrTypeMismatch = errors.New("type mismatch")
	// ErrOutOfRange: index, number, date or time out of range.
	ErrOutOfRange = errors.New("value out of range")
	// ErrAlreadyExists: the rename target exists.
	ErrAlreadyExists = errors.New("already exists")
	// ErrUnsupported: the edit cannot be made without changing other content.
	ErrUnsupported = errors.New("unsupported operation")
	// ErrEncoding: invalid or unrepresentable text.
	ErrEncoding = errors.New("encoding error")
	// ErrSyntax: the input does not parse.
	ErrSyntax = errors.New("syntax error")
	// ErrTransaction: invalid use of Edit or an expired node.
	ErrTransaction = errors.New("invalid transaction state")
)
