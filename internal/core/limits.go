package core

import (
	"fmt"

	"github.com/dgavrilov/intact"
)

const (
	// MaxDocumentBytes limits the decoded UTF-8 revision, excluding the BOM.
	MaxDocumentBytes = 64 << 20
	// MaxDepth limits the number of keys and indexes below the root.
	MaxDepth = 256
)

func parseRevision(b Backend, text []byte) (*Item, error) {
	if len(text) > MaxDocumentBytes {
		return nil, errTooLarge()
	}
	root, err := b.Parse(text)
	if err == nil && allowsRepeats(b) {
		markRepeated(root)
	}
	return root, err
}

func errTooLarge() error {
	return fmt.Errorf("%w: document exceeds %d bytes", intact.ErrUnsupported, MaxDocumentBytes)
}
