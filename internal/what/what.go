// Package what is WHAT.EXE, a utility that shows what each user on the
// system is running (docs/planning/PHASE-159 - WHAT utility.md). It is
// a PL/I program, compiled with govax's own compiler, that asks VMS about
// every process with $GETJPIW, and uses nothing govax has that VMS 7.1
// lacks, so the same program runs on VMS, built there from the MACRO
// govax's compiler makes of it: the image govax links has govax's own
// CLI$ routines, which a VAX can't run (testdata/what159's round 3).
// A system manager turns it on by
// installing it with the WORLD privilege, so it can see every user's
// processes, and adding its verb with SET COMMAND (WHAT.TXT says how).
//
// The sources are here:
//
//	src/what.pli       the program, commented for a reader new to PL/I
//	                   and to VMS
//	src/what.cld       the WHAT verb's definition, for SET COMMAND
//	src/what.hlp       HELP WHAT, for a manager to add to HELPLIB
//	src/buildwhat.com  the DCL procedure that builds WHAT.EXE on govax
//	src/what.txt       what the files are, and how a manager turns WHAT
//	                   on, on govax and on VMS
//	what.exe           the image, generated from the source and committed
//
// "go generate ./internal/what" rebuilds what.exe with govax's own
// compiler, assembler, and linker (internal/what/build), and a test
// checks that the committed image is what the sources build. On the
// system volume (internal/sysvol) the image is SYS$SYSTEM:WHAT.EXE, and
// the files in src are in SYS$EXAMPLES (ExampleFiles).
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
