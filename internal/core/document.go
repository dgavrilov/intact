// Package core manages document revisions and format-independent operations.
package core

import (
	"bytes"
	"fmt"
	"io"
	"slices"

	"github.com/dgavrilov/intact"
)

// Item describes one immutable value. Mapping keys and children share indexes.
//
// Start and End hold the value token. From and To hold the whole entry: the
// attached head comment, the key, the value and the same-line or foot comment,
// with the final line break in line-based formats. Separators between entries
// stay outside. To <= From marks an entry that is not one contiguous region.
type Item struct {
	Kind       intact.Kind
	Scalar     any
	Keys       []string
	Children   []*Item
	Start, End int
	From, To   int
	Meta       any
}

// Change contains a checked operation against the current revision.
type Change struct {
	Op             Operation
	Path           []any
	Target, Parent *Item
	Value          any
	Name           string
	Index          int
	Comments       intact.Comments
}

// Backend consumes immutable UTF-8 bytes and returns a fresh buffer for every edit.
type Backend interface {
	Parse([]byte) (*Item, error)
	Apply([]byte, *Item, Change) ([]byte, error)
	Comments([]byte, *Item, []any, *Item) (intact.Comments, error)
}

// Splice replaces the half-open interval [start,end) without mutating src.
func Splice(src []byte, start, end int, replacement []byte) []byte {
	out := make([]byte, 0, len(src)-(end-start)+len(replacement))
	out = append(out, src[:start]...)
	out = append(out, replacement...)
	return append(out, src[end:]...)
}

type revision struct {
	root       *Item
	text, body []byte
}
type transaction struct {
	failure error
	closed  bool
}

// Document owns an editable source. It is not safe for concurrent use.
type Document struct {
	backend  Backend
	charset  charset
	original []byte
	revision
	active *transaction
	tx     *transaction
}

// Parse decodes and validates an existing document.
func Parse(b Backend, data []byte, opts ...intact.Option) (*Document, error) {
	c, err := selectEncoding(data, opts)
	if err != nil {
		return nil, err
	}
	text, err := c.decode(data)
	if err != nil {
		return nil, err
	}
	body := text
	if c.id != intact.UTF8 {
		body = bytes.Clone(data[len(c.marker):])
	}
	return open(b, c, text, body)
}

// New initializes a format's empty mapping in the selected encoding.
func New(b Backend, empty []byte, opts ...intact.Option) (*Document, error) {
	c, err := selectEncoding(nil, opts)
	if err != nil {
		return nil, err
	}
	body, err := c.encode(empty)
	if err != nil {
		return nil, err
	}
	return open(b, c, empty, body)
}
func open(b Backend, c charset, text, body []byte) (*Document, error) {
	root, err := b.Parse(text)
	if err != nil {
		return nil, parseError(err)
	}
	return &Document{backend: b, charset: c, original: text, revision: revision{root: root, text: text, body: body}}, nil
}

// At resolves literal keys and zero-based indexes on each access. No steps selects the root.
func (d *Document) At(path ...any) Node { return Node{d: d, path: slices.Clone(path)} }

// Bytes returns a copy in the source encoding, including any original BOM.
func (d *Document) Bytes() ([]byte, error) { return slices.Concat(d.charset.marker, d.body), nil }

// WriteTo writes the current revision without resetting Modified.
func (d *Document) WriteTo(w io.Writer) (int64, error) {
	var total int64
	for _, p := range [][]byte{d.charset.marker, d.body} {
		if len(p) == 0 {
			continue
		}
		n, err := w.Write(p)
		total += int64(n)
		if err != nil {
			return total, fmt.Errorf("write: %w", err)
		}
		if n != len(p) {
			return total, io.ErrShortWrite
		}
	}
	return total, nil
}

// Modified reports a byte difference from the initial revision.
func (d *Document) Modified() bool { return !bytes.Equal(d.original, d.text) }

// Encoding reports the resolved character encoding.
func (d *Document) Encoding() intact.Encoding { return d.charset.id }

// HasBOM reports whether the source has a byte order mark.
func (d *Document) HasBOM() bool { return len(d.charset.marker) > 0 }

// ready rejects a node of a closed transaction, a zero Node and a zero
// Document. Only Parse and New create a usable document.
func (d *Document) ready() error {
	if d != nil && d.tx != nil && d.tx.closed {
		return intact.ErrTransaction
	}
	if d == nil || d.root == nil {
		return fmt.Errorf("%w: document is not initialized; use Parse or New", intact.ErrInvalidPath)
	}
	return nil
}

func (tx *transaction) abort(err error) error {
	if tx != nil && tx.failure == nil {
		tx.failure = err
	}
	return err
}

// Edit publishes all changes together. An ignored mutation error also aborts the transaction.
func (d *Document) Edit(fn func(Node) error) error {
	if err := d.ready(); err != nil {
		return err
	}
	if d.active != nil {
		return d.active.abort(intact.ErrTransaction)
	}
	tx := &transaction{}
	work := *d
	work.tx = tx
	d.active = tx
	defer func() {
		d.active = nil
		tx.closed = true
		work.revision = revision{}
		work.original = nil
	}()
	if err := fn(work.At()); err != nil {
		return err
	}
	if tx.failure != nil {
		return tx.failure
	}
	d.revision = work.revision
	return nil
}

func (d *Document) commit(c Change) error {
	text, err := d.backend.Apply(d.text, d.root, c)
	if err != nil {
		return classify("apply", err)
	}
	text = preserveEnding(d.text, text)
	if bytes.Equal(text, d.text) {
		return fmt.Errorf("%w: edit produced no change", intact.ErrUnsupported)
	}
	root, err := d.backend.Parse(text)
	if err != nil {
		return fmt.Errorf("%w: edit output does not parse: %w", intact.ErrUnsupported, err)
	}
	candidate := Document{backend: d.backend, revision: revision{root: root, text: text}}
	if !candidate.verify(d, c) {
		return fmt.Errorf("%w: edit did not produce the requested result", intact.ErrUnsupported)
	}
	body, err := d.charset.encode(text)
	if err != nil {
		return err
	}
	d.revision = revision{root: root, text: text, body: body}
	return nil
}
