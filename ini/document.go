package ini

//go:generate go run ../internal/facade/gen

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// RejectNull identifies formats without a null literal.
func (backend) RejectNull() bool { return true }

// RepeatedKeys keeps a repeated key; reads use its last occurrence.
func (backend) RepeatedKeys() bool { return true }

// Parse reads an independent copy of data.
func Parse(data []byte, opts ...intact.Option) (*Document, error) {
	return newDocument(core.Parse(backend{}, data, opts...))
}

// New creates an empty mapping with the requested encoding.
func New(opts ...intact.Option) (*Document, error) {
	return newDocument(core.New(backend{}, nil, opts...))
}
