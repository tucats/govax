// Command mkforsysdef writes govax's FORTRAN definition modules as a text
// library, so they can be read with LIBRARY/LIST and LIBRARY/EXTRACT:
//
//	go run ./internal/fortran/sysdef/mkforsysdef [file]
//
// The file is by default FORSYSDEF.TLB in the current directory. Nothing needs
// it to compile: the FORTRAN command has the same modules built in, and searches
// them last (internal/fortran/sysdef). "go generate ./internal/sysdeflib" runs
// it to write the committed copy the system volume carries as
// SYS$LIBRARY:FORSYSDEF.TLB.
//
// The library is made at sysdef.LibraryTime, and written only when the
// modules, or the librarian that lays them out, changed; it then names
// the govax version in cmd/govax/tools/buildver.txt (internal/buildver,
// docs/planning/PHASE-195 - build versions.md). So run it in the govax
// source tree, where that file is found.
package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/fortran/sysdef"
)

func main() {
	file := "FORSYSDEF.TLB"
	if len(os.Args) > 1 {
		file = os.Args[1]
	}

	// buildver.Generate keeps a library that is already what the modules
	// make with the version it names, and otherwise writes one naming
	// the present version.
	if _, err := buildver.Generate(file, func(version string) ([]byte, error) {
		return sysdef.Library(sysdef.LibraryTime, version)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "mkforsysdef: %v\n", err)
		os.Exit(1)
	}
}
