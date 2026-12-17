// Package toml edits TOML documents without reformatting unrelated content.
package toml

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// Document owns the source and its current revision.
type Document = core.Document

// Node selects a path in a document or transaction.
type Node = core.Node

// RejectNull identifies formats without a null literal.
func (backend) RejectNull() bool { return true }

// Parse reads an independent copy of data.
func Parse(data []byte, opts ...intact.Option) (*Document, error) {
	return core.Parse(backend{}, data, opts...)
}

// New creates an empty mapping with the requested encoding.
func New(opts ...intact.Option) (*Document, error) {
	return core.New(backend{}, nil, opts...)
}
