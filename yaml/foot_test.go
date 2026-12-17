package yaml_test

import (
	"slices"
	"testing"

	"github.com/dgavrilov/intact/yaml"
)

func TestRootFootAfterNestedFoot(t *testing.T) {
	d, err := yaml.Parse([]byte("a:\n  b: 1\n  # foot of a\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err = d.At().SetFootComment("root"); err != nil {
		t.Fatal(err)
	}
	out, _ := d.Bytes()
	if string(out) != "a:\n  b: 1\n  # foot of a\n# root\n" {
		t.Fatalf("got %q", out)
	}
	if c, err := d.At("a").Comments(); err != nil || !slices.Equal(c.Foot, []string{"foot of a"}) {
		t.Fatalf("a lost its foot: %#v %v", c, err)
	}
}
