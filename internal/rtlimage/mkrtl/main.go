// Command mkrtl builds each of govax's run-time library images
// (internal/rtlimage's Libraries) from its sources and writes it beside
// them, as <name>.exe; "go generate ./internal/rtlimage" runs it.
package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/rtlimage/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/rtlimage, so the sources are in ".". Reading them from the
	// directory rather than the embedded copy builds from the sources as
	// they are now.
	for _, lib := range rtlimage.Libraries {
		image, err := build.Build(os.DirFS("."), lib)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mkrtl: %s: %v\n", lib.Name, err)
			os.Exit(1)
		}

		if err := os.WriteFile(lib.ImageFile(), image, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "mkrtl: %v\n", err)
			os.Exit(1)
		}
	}
}
