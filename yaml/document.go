package yaml

//go:generate go run ../internal/facade/gen

import (
	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/internal/core"
)

// Parse reads an independent copy of data.
func Parse(data []byte, opts ...intact.Option) (*Document, error) {
	return newDocument(core.Parse(backend{}, data, opts...))
}

// Documents returns the number of documents in the stream. The root is the
// first one. A stream without a document and a zero Document return 0.
func (d *Document) Documents() int {
	root := d.doc.Root()
	if root == nil {
		return 0
	}
	return siteOf(root).documents
}

// New creates an empty mapping with the requested encoding.
func New(opts ...intact.Option) (*Document, error) {
	return newDocument(core.New(backend{}, []byte("{}"), opts...))
}
