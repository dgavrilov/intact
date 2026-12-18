package intact_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/dgavrilov/intact"
	"github.com/dgavrilov/intact/jsonc"
	"github.com/dgavrilov/intact/yaml"
)

func TestParseErrorClass(t *testing.T) {
	if _, err := yaml.Parse([]byte("a: [1,\n")); !errors.Is(err, intact.ErrSyntax) || errors.Is(err, intact.ErrUnsupported) {
		t.Fatalf("syntax: %v", err)
	}
	// A valid YAML document with a non-string key cannot be represented.
	if _, err := yaml.Parse([]byte("1: a\n")); !errors.Is(err, intact.ErrUnsupported) || errors.Is(err, intact.ErrSyntax) {
		t.Fatalf("unsupported: %v", err)
	}
}

func TestReadErrorContext(t *testing.T) {
	d, err := jsonc.Parse([]byte(`{"a": {"b": 1}, "c": 2}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.At("c").Len(); !errors.Is(err, intact.ErrTypeMismatch) || !strings.Contains(err.Error(), `len ["c"]`) {
		t.Fatal(err)
	}
}
