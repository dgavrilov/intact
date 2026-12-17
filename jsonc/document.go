// Package jsonc edits JSON and JSONC documents without reformatting unrelated content.
package jsonc

//go:generate go run ../internal/facade/gen

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// Parse reads an independent copy of data.
func Parse(data []byte, opts ...intact.Option) (*Document, error) {
	return newDocument(core.Parse(backend{}, data, opts...))
}

// New creates an empty mapping with the requested encoding.
func New(opts ...intact.Option) (*Document, error) {
	return newDocument(core.New(backend{}, []byte("{}"), opts...))
}

// ParseStrict rejects comments and trailing commas, including in subsequent edits.
func ParseStrict(data []byte, opts ...intact.Option) (*Document, error) {
	return newDocument(core.Parse(backend{strict: true}, data, opts...))
}
