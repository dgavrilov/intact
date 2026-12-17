// Command gen writes api.go for the package that runs go generate.
package main

import (
	"fmt"
	"os"

	"github.com/dgavrilov/intact/internal/facade"
)

func main() {
	src, err := facade.Render(os.Getenv("GOPACKAGE"))
	if err == nil {
		err = os.WriteFile("api.go", src, 0o600) //nolint:gosec // constant path; only the content depends on GOPACKAGE
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "facade:", err)
		os.Exit(1)
	}
}
