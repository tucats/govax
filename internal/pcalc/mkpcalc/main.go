// Command mkpcalc builds PCALC.EXE from its sources and writes it to
// pcalc.exe, beside them; "go generate ./internal/pcalc" runs it.
package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/pcalc"
	"github.com/tucats/govax/internal/pcalc/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/pcalc, so the sources are in ".". Reading them from the
	// directory rather than the embedded copy builds from the sources as
	// they are now.
	image, err := build.Build(os.DirFS("."))
	if err != nil {
		fmt.Fprintf(os.Stderr, "mkpcalc: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(pcalc.ImageFile, image, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "mkpcalc: %v\n", err)
		os.Exit(1)
	}
}
