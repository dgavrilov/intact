// Package core manages document revisions and format-independent operations.
package core

import (
	"bytes"
	"fmt"
	"io"
	"slices"

	"github.com/dgavrilov/intact"
)

type revision struct {
	root       *Item
	text, body []byte
	lookup     lookupCache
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
	root, err := parseRevision(b, text)
	if err != nil {
		return nil, parseError(err)
	}
	return &Document{backend: b, charset: c, original: text, revision: revision{root: root, text: text, body: body}}, nil
}

// At resolves literal keys and zero-based indexes on each access. No steps selects the root.
func (d *Document) At(path ...any) Node { return Node{d: d, path: slices.Clone(path)} }

// Bytes returns a copy in the source encoding, including any original BOM.
func (d *Document) Bytes() ([]byte, error) {
	if err := d.ready(); err != nil {
		return nil, err
	}
	return slices.Concat(d.charset.marker, d.body), nil
}

// WriteTo writes the current revision without resetting Modified.
func (d *Document) WriteTo(w io.Writer) (int64, error) {
	if err := d.ready(); err != nil {
		return 0, err
	}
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

// Root returns the item of the current revision for format-specific reads.
// The caller must not change it.
func (d *Document) Root() *Item { return d.root }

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

func (d *Document) commit(c Change) error {
	text, err := d.backend.Apply(d.text, d.root, c)
	if err != nil {
		return classify("apply", err)
	}
	text = preserveEnding(d.text, text)
	if bytes.Equal(text, d.text) {
		return fmt.Errorf("%w: edit produced no change", intact.ErrUnsupported)
	}
	root, err := parseRevision(d.backend, text)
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
