// Command mkdclshr builds DCLSHR.EXE and TYPE.EXE from their sources and
// writes them to dclshr.exe and type.exe, beside them; "go generate
// ./internal/dclshr" runs it.
//
// An image is written only when what builds it changed, and is then
// stamped with the govax version in cmd/govax/tools/buildver.txt
// (internal/buildver, docs/planning/PHASE-195 - build versions.md).
package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/dclshr/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/dclshr, so the sources are in ".". Reading them from the
	// directory rather than the embedded copy builds from the sources as
	// they are now.
	//
	// buildver.Generate writes an image only if it changed, naming the
	// govax build in cmd/govax/tools/buildver.txt: if the committed image
	// is what the sources build with the version it names, it stays.
	// DCLSHR first, then TYPE, linked against the DCLSHR.EXE now beside
	// the sources.
	sources := os.DirFS(".")

	if _, err := buildver.Generate(dclshr.ImageFile, func(version string) ([]byte, error) {
		return build.Shareable(sources, version)
	}); err != nil {
		fail(err)
	}

	shr, err := os.ReadFile(dclshr.ImageFile)
	if err != nil {
		fail(err)
	}

	if _, err := buildver.Generate(dclshr.TypeImageFile, func(version string) ([]byte, error) {
		return build.Type(sources, shr, version)
	}); err != nil {
		fail(err)
	}
}

// fail reports err and ends the generator.
func fail(err error) {
	fmt.Fprintf(os.Stderr, "mkdclshr: %v\n", err)
	os.Exit(1)
}
