package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/plirtl/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/plirtl, so the sources are in ".". Reading them from the
	// directory rather than the embedded copy builds from the sources as
	// they are now.
	//
	// buildver.Generate writes the image only if it changed, naming the
	// govax build in cmd/govax/tools/buildver.txt: if the committed image
	// is what the sources build with the version it names, it stays.
	if _, err := buildver.Generate(plirtl.ImageFile, func(version string) ([]byte, error) {
		return build.Build(os.DirFS("."), version)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "mkplirtl: %v\n", err)
		os.Exit(1)
	}
}
