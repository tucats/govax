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

		// The library's message file, by the same rule.
		if lib.Messages == "" {
			continue
		}

		if _, err := buildver.Generate(lib.MessageFile(), func(version string) ([]byte, error) {
			return build.BuildMessageFile(os.DirFS("."), lib, version)
		}); err != nil {
			fmt.Fprintf(os.Stderr, "mkrtl: %s: %v\n", lib.MessageName(), err)
			os.Exit(1)
		}
	}
}
