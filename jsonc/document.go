// Package jsonc edits JSON and JSONC documents without reformatting unrelated content.
package jsonc

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// Document owns the source and its current revision.
type Document = core.Document

// Node selects a path in a document or transaction.
type Node = core.Node

// Parse reads an independent copy of data.
func Parse(data []byte, opts ...intact.Option) (*Document, error) {
	return core.Parse(backend{}, data, opts...)
}

// New creates an empty mapping with the requested encoding.
func New(opts ...intact.Option) (*Document, error) {
	return core.New(backend{}, []byte("{}"), opts...)
}

// ParseStrict rejects comments and trailing commas, including in subsequent edits.
func ParseStrict(data []byte, opts ...intact.Option) (*Document, error) {
	return core.Parse(backend{strict: true}, data, opts...)
}
