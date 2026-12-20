// Command mkstarlet builds govax's STARLET.MLB from its sources, all in
// internal/bootdata/files. It's run by "go generate ./internal/bootdata",
// from that directory.
//
// The library is written only when what builds it changed, and is then
// stamped with the govax version in cmd/govax/tools/buildver.txt, its
// librarian "GOVAX Librarian V..." (internal/buildver,
// docs/planning/PHASE-195 - build versions.md).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/buildver"
)

func main() {
	src, err := bootdata.StarletSources(os.DirFS("files"))
	if err != nil {
		fail(err)
	}

	// buildver.Generate writes the library only if it changed: if the
	// committed library is what the sources build with the version it
	// names, it stays.
	if _, err := buildver.Generate(filepath.Join("files", bootdata.StarletLibrary), func(version string) ([]byte, error) {
		return bootdata.BuildStarlet(src, version)
	}); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "mkstarlet:", err)
	os.Exit(1)
}
