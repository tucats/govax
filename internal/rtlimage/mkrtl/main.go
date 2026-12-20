// Command mkrtl builds each of govax's run-time library images
// (internal/rtlimage's Libraries) from its sources and writes it beside
// them, as <name>.exe; "go generate ./internal/rtlimage" runs it.
//
// An image is written only when what builds it changed, and is then
// stamped with the govax version in cmd/govax/tools/buildver.txt
// (internal/buildver, docs/planning/PHASE-195 - build versions.md).
package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/rtlimage/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/rtlimage, so the sources are in ".". Reading them from the
	// directory rather than the embedded copy builds from the sources as
	// they are now.
	//
	// buildver.Generate writes an image only if it changed, naming the
	// govax build in cmd/govax/tools/buildver.txt: if the committed image
	// is what the sources build with the version it names, it stays.
	for _, lib := range rtlimage.Libraries {
		if _, err := buildver.Generate(lib.ImageFile(), func(version string) ([]byte, error) {
			return build.Build(os.DirFS("."), lib, version)
		}); err != nil {
			fmt.Fprintf(os.Stderr, "mkrtl: %s: %v\n", lib.Name, err)
			os.Exit(1)
		}
	}
}
