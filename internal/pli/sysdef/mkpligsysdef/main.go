// Command mkpligsysdef writes govax's PL/I definition modules as a text
// library, so they can be read with LIBRARY/LIST and LIBRARY/EXTRACT:
//
//	go run ./internal/pli/sysdef/mkpligsysdef [file]
//
// The file is by default PLIGSYSDEF.TLB in the current directory. Nothing
// needs it to compile: the PLI command has the same modules built in, and
// searches them last (internal/pli/sysdef). "go generate
// ./internal/sysdeflib" runs it to write the committed copy the system
// volume carries as SYS$LIBRARY:PLIGSYSDEF.TLB, named so that it never
// replaces a copy of VMS's PLISYSDEF.TLB put there.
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
	"github.com/tucats/govax/internal/pli/sysdef"
)

func main() {
	file := "PLIGSYSDEF.TLB"
	if len(os.Args) > 1 {
		file = os.Args[1]
	}

	// buildver.Generate keeps a library that is already what the modules
	// make with the version it names, and otherwise writes one naming
	// the present version.
	if _, err := buildver.Generate(file, func(version string) ([]byte, error) {
		return sysdef.Library(sysdef.LibraryTime, version)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "mkpligsysdef: %v\n", err)
		os.Exit(1)
	}
}
