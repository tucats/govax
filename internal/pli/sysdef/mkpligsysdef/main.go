// Command mkpligsysdef writes govax's PL/I definition modules as a text
// library, so they can be read with LIBRARY/LIST and LIBRARY/EXTRACT:
//
//	go run ./internal/pli/sysdef/mkpligsysdef [file]
//
// The file is by default PLIGSYSDEF.TLB in the current directory. Nothing
// needs it to compile: the PLI command has the same modules built in, and
// searches them last (internal/pli/sysdef). The system volume has a copy,
// SYS$LIBRARY:PLIGSYSDEF.TLB, named so that it never replaces a copy of
// VMS's PLISYSDEF.TLB put there.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/tucats/govax/internal/pli/sysdef"
)

func main() {
	file := "PLIGSYSDEF.TLB"
	if len(os.Args) > 1 {
		file = os.Args[1]
	}

	library, err := sysdef.Library(time.Now())
	if err == nil {
		err = os.WriteFile(file, library, 0o644)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "mkpligsysdef: %v\n", err)
		os.Exit(1)
	}
}
