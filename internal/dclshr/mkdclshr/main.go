// Command mkdclshr builds DCLSHR.EXE and TYPE.EXE from their sources and
// writes them to dclshr.exe and type.exe, beside them; "go generate
// ./internal/dclshr" runs it.
package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/dclshr/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/dclshr, so the sources are in ".". Reading them from the
	// directory rather than the embedded copy builds from the sources as
	// they are now.
	images, err := build.Build(os.DirFS("."))
	if err != nil {
		fmt.Fprintf(os.Stderr, "mkdclshr: %v\n", err)
		os.Exit(1)
	}

	for _, f := range []struct {
		name string
		data []byte
	}{{dclshr.ImageFile, images.DCLSHR}, {dclshr.TypeImageFile, images.Type}} {
		if err := os.WriteFile(f.name, f.data, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "mkdclshr: %v\n", err)
			os.Exit(1)
		}
	}
}
