// Package dclshr is DCLSHR.EXE, a shareable image of routines for DCL
// commands written as programs, and TYPE.EXE, the first such command
// (docs/planning/PHASE-154 - native TYPE.md). Both are PL/I, compiled
// with govax's own compiler, so that they run as VAX code, as VMS's own
// commands do, and show how a VMS command is written.
//
// DCL runs TYPE.EXE for the TYPE command because CONSOLE.DCL's verb TYPE
// names it (/image=SYS$SYSTEM:TYPE.EXE). The verb also has a handler in
// Go, internal/dclcmd's Type, which DCL runs instead when the image isn't
// there, and for what an image can't do (a host file).
//
// The sources are here:
//
//	src/dclshr_vector.mar  DCLSHR's transfer vector, in MACRO: one entry
//	                       per routine, at offsets that never change
//	src/dclfiles.pli       the file list routines: DCL$FILE_LIST,
//	                       DCL$NEXT_FILE, DCL$END_FILE_LIST, and
//	                       DCL$FILE_MESSAGE
//	src/dclshr.inc         what a caller %INCLUDEs: the routines' ENTRY
//	                       declarations and constants
//	src/filelist.inc       what a file list holds between calls
//	src/rmsblocks.inc      RMS's FAB, NAM, RAB, XABDAT, and XABPRO as
//	                       PL/I structures
//	src/type.pli           the TYPE command
//	dclshr.opt, type.opt   the LINK options that make the two images
//	builddclshr.com        the DCL procedure that builds them on govax
//	readme.txt             what the examples directory holds, and how to
//	                       change TYPE safely
//	mytype.cld             a verb, MYTYPE, to try a changed TYPE.EXE
//	dclshr.exe, type.exe   the images, generated from the sources and
//	                       committed
//
// "go generate ./internal/dclshr" rebuilds both images with govax's own
// compiler, assembler, and linker (internal/dclshr/build), and a test
// checks that the committed images are what the sources build. On the
// system volume they are SYS$SHARE:DCLSHR.EXE and SYS$SYSTEM:TYPE.EXE,
// and the sources are in SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR].
//
// DCLSHR is also built into govax (internal/builtinimage), found last
// when a program that uses it runs, so that TYPE.EXE runs even when
// SYS$SHARE:DCLSHR.EXE is missing.
package dclshr

import (
	"embed"
	"path"
	"strings"
)

//go:generate go run ./mkdclshr

// Name is the shareable image's name, as a program's list of shareable
// images names it.
const Name = "DCLSHR"

// Files holds the sources, the options files, the build procedure, and
// the built images.
//
//go:embed src/*.pli src/*.inc src/*.mar dclshr.opt type.opt builddclshr.com readme.txt mytype.cld dclshr.exe type.exe
var Files embed.FS

// The files' names in Files.
const (
	SourceDir      = "src"
	OptionsFile    = "dclshr.opt"
	TypeOptions    = "type.opt"
	ImageFile      = "dclshr.exe"
	TypeImageFile  = "type.exe"
	ProcedureFile  = "builddclshr.com"
	ReadmeFile     = "readme.txt"
	MyTypeFile     = "mytype.cld"
	TypeSourceName = "TYPE"
)

// image and typeImage are the embedded images' contents.
var (
	image     = mustRead(ImageFile)
	typeImage = mustRead(TypeImageFile)
)

// Image returns the embedded DCLSHR.EXE's contents, and true, if name is
// DCLSHR (in any case). The bytes are shared: the caller must not change
// them.
func Image(name string) ([]byte, bool) {
	if !strings.EqualFold(strings.TrimSpace(name), Name) {
		return nil, false
	}

	return image, true
}

// TypeImage returns TYPE.EXE's contents. The bytes are shared: the caller
// must not change them.
func TypeImage() []byte { return typeImage }

// SourceFile is the name in Files of the source of an object module, by
// its name: src/dclfiles.pli for DCLFILES, src/dclshr_vector.mar for
// DCLSHR_VECTOR. mar says which: a MACRO module or a PL/I one.
func SourceFile(name string, mar bool) string {
	ext := ".pli"
	if mar {
		ext = ".mar"
	}

	return path.Join(SourceDir, strings.ToLower(name)+ext)
}

// IncludeFile is the name in Files of an include file, as a %INCLUDE
// statement names it ('DCLSHR.INC'): src/dclshr.inc.
func IncludeFile(name string) string {
	return path.Join(SourceDir, strings.ToLower(name))
}

// mustRead reads one of the embedded files, which is there by
// construction.
func mustRead(name string) []byte {
	data, err := Files.ReadFile(name)
	if err != nil {
		panic("dclshr: " + err.Error())
	}

	return data
}
