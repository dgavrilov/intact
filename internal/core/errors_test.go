package core

import (
	"errors"
	"testing"

	"github.com/dgavrilov/intact"
)

var errBackend = errors.New("backend failure")

type failingBackend struct{}

func (failingBackend) Parse([]byte) (*Item, error) {
	return &Item{Kind: intact.Object, Keys: []string{"a"}, Children: []*Item{{Kind: intact.String, Scalar: "1"}}}, nil
}

func (failingBackend) Apply([]byte, *Item, Change) ([]byte, error) { return nil, errBackend }

func (failingBackend) Comments([]byte, *Item, []any, *Item) (intact.Comments, error) {
	return intact.Comments{}, errBackend
}

func TestUnclassifiedBackendErrors(t *testing.T) {
	d, err := Parse(failingBackend{}, []byte("a=1"))
	if err != nil {
		t.Fatal(err)
	}
	err = d.At("a").Set("2")
	if !errors.Is(err, intact.ErrUnsupported) || !errors.Is(err, errBackend) {
		t.Fatalf("apply: %v", err)
	}
	if _, err = d.At("a").Comments(); !errors.Is(err, intact.ErrUnsupported) || !errors.Is(err, errBackend) {
		t.Fatalf("comments: %v", err)
	}
	if d.Modified() {
		t.Fatal("failed edit modified document")
	}
}
