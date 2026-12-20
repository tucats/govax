// Package sysdeflib holds the committed text libraries of govax's
// definition modules, which the system volume carries in SYS$LIBRARY:
// FORSYSDEF.TLB, FORTRAN's (internal/fortran/sysdef), and PLIGSYSDEF.TLB,
// PL/I's (internal/pli/sysdef). The compilers don't read them: each has
// its modules built in and searches them last. The libraries are there
// for a user to read with LIBRARY/LIST and LIBRARY/EXTRACT, or to copy and
// change.
//
// "go generate ./internal/sysdeflib" writes them (mkforsysdef and
// mkpligsysdef), each made at its package's fixed LibraryTime, and only
// when its modules or the librarian changed, so a library keeps the govax
// build version it names until then (internal/buildver,
// docs/planning/PHASE-195 - build versions.md, Decision 10). Committed,
// they aren't built at each refresh of the system volume, and every
// system volume takes a new copy only when one really changed.
package sysdeflib

import "io/fs"

//go:generate go run ../fortran/sysdef/mkforsysdef forsysdef.tlb
//go:generate go run ../pli/sysdef/mkpligsysdef pligsysdef.tlb

// The libraries' file names in this directory and in Files.
const (
	FortranFile = "forsysdef.tlb"
	PLIFile     = "pligsysdef.tlb"
)

// Files holds the two libraries: embed_files.go's embed.FS in a plain
// build, embed_zip.go's archive in a release build.
var Files fs.FS = files

// Read returns one of the libraries, by its name in Files.
func Read(name string) ([]byte, error) {
	return fs.ReadFile(Files, name)
}
