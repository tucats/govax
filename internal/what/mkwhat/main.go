// Command mkwhat builds WHAT.EXE from its source and writes it to
// what.exe, beside it; "go generate ./internal/what" runs it.
package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/what"
	"github.com/tucats/govax/internal/what/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/what, so the source is in "src". Reading it from the
	// directory rather than the embedded copy builds from the source as
	// it is now.
	image, err := build.Build(os.DirFS("."))
	if err != nil {
		fmt.Fprintf(os.Stderr, "mkwhat: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(what.ImageFile, image, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "mkwhat: %v\n", err)
		os.Exit(1)
	}
}
