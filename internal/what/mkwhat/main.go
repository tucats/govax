// Command mkwhat builds WHAT.EXE from its source and writes it to
// what.exe, beside it; "go generate ./internal/what" runs it.
//
// An image is written only when what builds it changed, and is then
// stamped with the govax version in cmd/govax/tools/buildver.txt
// (internal/buildver, docs/planning/PHASE-195 - build versions.md).
package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/what"
	"github.com/tucats/govax/internal/what/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/what, so the source is in "src". Reading it from the
	// directory rather than the embedded copy builds from the source as
	// it is now.
	//
	// buildver.Generate writes the image only if it changed, naming the
	// govax build in cmd/govax/tools/buildver.txt: if the committed image
	// is what the source builds with the version it names, it stays.
	if _, err := buildver.Generate(what.ImageFile, func(version string) ([]byte, error) {
		return build.Build(os.DirFS("."), version)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "mkwhat: %v\n", err)
		os.Exit(1)
	}
}
