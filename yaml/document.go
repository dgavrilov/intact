// Package yaml edits YAML documents without reformatting unrelated content.
package yaml

//go:generate go run ../internal/facade/gen

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// Parse reads an independent copy of data.
func Parse(data []byte, opts ...intact.Option) (*Document, error) {
	return newDocument(core.Parse(streamBackend{}, data, opts...))
}

// New creates an empty mapping with the requested encoding.
func New(opts ...intact.Option) (*Document, error) {
	return newDocument(core.New(streamBackend{}, []byte("{}"), opts...))
}
