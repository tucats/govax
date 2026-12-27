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
