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
