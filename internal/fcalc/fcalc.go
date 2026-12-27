package fcalc

import (
	"io/fs"
	"path"
	"strings"
)

//go:generate go run ./mkfcalc

// Files holds fcalc's sources, the build procedure, and the built image.
//
// Which build embeds them, and how, is embed_files.go's and
// embed_zip.go's (internal/embedzip).
var Files fs.FS = files

// The files' names in Files.
const (
	SourceDir     = "src"
	OrderFile     = "src/compiles.txt"
	ImageFile     = "fcalc.exe"
	ProcedureFile = "buildfcalc.com"
)

// Image returns FCALC.EXE's contents. The bytes are shared: the caller
// must not change them.
func Image() []byte { return mustRead(ImageFile) }

// Modules returns fcalc's modules by name, uppercase, in the order they
// are compiled, read from fsys (laid out as Files is): FCPLATFORM first,
// FCALC, the main program, last.
func Modules(fsys fs.FS) ([]string, error) {
	text, err := fs.ReadFile(fsys, OrderFile)
	if err != nil {
		return nil, err
	}

	return strings.Fields(strings.ToUpper(string(text))), nil
}

// SourceFile is the name in Files of a module's source: src/fckinds.f90
// for FCKINDS.
func SourceFile(module string) string {
	return path.Join(SourceDir, strings.ToLower(module)+".f90")
}

// mustRead reads one of the embedded files, which is there by
// construction.
func mustRead(name string) []byte {
	data, err := fs.ReadFile(Files, name)
	if err != nil {
		panic("fcalc: " + err.Error())
	}

	return data
}
