package what

import (
	"io/fs"
	"path"
	"strings"
)

//go:generate go run ./mkwhat

// Files holds the sources, the build procedure, and the built image.
//
// Which build embeds them, and how, is embed_files.go's and
// embed_zip.go's (internal/embedzip).
var Files fs.FS = files

// The files' names in Files.
const (
	SourceFile    = "src/what.pli"
	CommandFile   = "src/what.cld"
	HelpFile      = "src/what.hlp"
	ProcedureFile = "src/buildwhat.com"
	TextFile      = "src/what.txt"
	ImageFile     = "what.exe"
)

// Name is the program's name, as its image header has it and as its
// source files are named on a VMS volume (WHAT.PLI, WHAT.CLD, ...).
const Name = "WHAT"

// Image returns WHAT.EXE's contents. The bytes are shared: the caller
// must not change them.
func Image() []byte { return image }

// ExampleFiles are the names in Files of the files that go in
// SYS$EXAMPLES, in the order the system volume lists them.
func ExampleFiles() []string {
	return []string{SourceFile, CommandFile, HelpFile, ProcedureFile, TextFile}
}

// VolumeName is the name a source file has on the system volume, in
// SYS$EXAMPLES: WHAT.PLI for src/what.pli.
func VolumeName(file string) string {
	return strings.ToUpper(path.Base(file))
}

// image is the embedded image's contents.
var image = mustRead(ImageFile)

// mustRead reads one of the embedded files, which is there by
// construction.
func mustRead(name string) []byte {
	data, err := fs.ReadFile(Files, name)
	if err != nil {
		panic("what: " + err.Error())
	}

	return data
}
