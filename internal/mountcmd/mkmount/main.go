package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/mountcmd"
	"github.com/tucats/govax/internal/mountcmd/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/mountcmd, so the sources are in "src". Reading them from
	// the directory rather than the embedded copies builds from the
	// sources as they are now.
	//
	// buildver.Generate writes an image only if it changed, naming the
	// govax build in cmd/govax/tools/buildver.txt: if the committed image
	// is what the sources build with the version it names, it stays.
	for _, p := range mountcmd.Programs {
		if _, err := buildver.Generate(p.Image, func(version string) ([]byte, error) {
			return build.Build(os.DirFS("."), p, version)
		}); err != nil {
			fmt.Fprintf(os.Stderr, "mkmount: %v\n", err)
			os.Exit(1)
		}
	}
}
