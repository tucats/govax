// Command mkmount builds VMOUNT.EXE and DISMOUNT.EXE from their sources
// and writes them beside them; "go generate ./internal/mountcmd" runs
// it.
//
// An image is written only when what builds it changed, and is then
// stamped with the govax version in cmd/govax/tools/buildver.txt
// (internal/buildver, docs/planning/PHASE-195 - build versions.md).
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
