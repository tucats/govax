// Command mkmount builds VMOUNT.EXE and DISMOUNT.EXE from their sources
// and writes them beside them; "go generate ./internal/mountcmd" runs
// it.
package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/mountcmd"
	"github.com/tucats/govax/internal/mountcmd/build"
)

func main() {
	// go generate runs a command in the directory of the file naming it,
	// internal/mountcmd, so the sources are in "src". Reading them from
	// the directory rather than the embedded copies builds from the
	// sources as they are now.
	for _, p := range mountcmd.Programs {
		image, err := build.Build(os.DirFS("."), p)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mkmount: %v\n", err)
			os.Exit(1)
		}

		if err := os.WriteFile(p.Image, image, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "mkmount: %v\n", err)
			os.Exit(1)
		}
	}
}
