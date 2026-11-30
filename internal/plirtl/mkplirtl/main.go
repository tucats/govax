// Command mkplirtl builds GOVAX$PLIRTL.EXE from its sources and writes it
// to plirtl.exe, beside them; "go generate ./internal/plirtl" runs it.
package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/plirtl/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/plirtl, so the sources are in ".". Reading them from the
	// directory rather than the embedded copy builds from the sources as
	// they are now.
	image, err := build.Build(os.DirFS("."))
	if err != nil {
		fmt.Fprintf(os.Stderr, "mkplirtl: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(plirtl.ImageFile, image, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "mkplirtl: %v\n", err)
		os.Exit(1)
	}
}
