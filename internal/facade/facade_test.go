package facade_test

import (
	"bytes"
	"io/fs"
	"os"
	"testing"

	"github.com/dgavrilov/intact/internal/facade"
)

func TestGeneratedFilesAreCurrent(t *testing.T) {
	root := os.DirFS("../..")
	for _, pkg := range facade.Packages {
		want, err := facade.Render(pkg)
		if err != nil {
			t.Fatal(err)
		}
		got, err := fs.ReadFile(root, pkg+"/api.go")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
			t.Errorf("%s/api.go is stale; run go generate ./...", pkg)
		}
	}
}
