// Package plirtl is PLIGRTL.EXE, the run-time library of govax's PL/I
// compiler (docs/planning/PHASE-119 - PLI support.md, Decision 13): a
// shareable image of routines written in MACRO-32, which a compiled PL/I
// program calls for what its own instructions don't do (stream and record
// I/O, conditions and ON-units, storage, STOP, ...).
//
// It plays the part VMS's PLIRTL.EXE plays for DIGITAL's VAX-11 PL/I, but
// it is govax's own design, not a copy of PLIRTL: its name says so,
// PLIGRTL after its routines' names, PLIG$... where PLIRTL's are PLI$...,
// so the two images can never be confused or collide on a system that has
// both. (It was GOVAX$PLIRTL until docs/planning/PHASE-135 - Errata.md
// renamed it to match its entry points.) A program compiled by govax's PLI command needs
// PLIGRTL; one compiled by VMS's PL/I compiler needs PLIRTL. The
// condition values the library signals, though, are VMS's own PLI$_
// values (Decision 16), so a program testing for PLI$_ENDFILE reads the
// same on both.
//
// The library is written in MACRO, as FTNRTL is (internal/ftnrtl), so its
// routines run as VAX code, are traced and debugged as any program's, and
// show how such a library is made on VMS. Its sources are here:
//
//	mar/plirtl_vector.mar  the transfer vector: one entry per routine, at
//	                       offsets that never change
//	mar/plirtl_*.mar       the routines, a module per subject
//	plirtl.opt             the LINK options that make the image
//	plirtl.exe             the image, generated from them and committed
//
// "go generate ./internal/plirtl" rebuilds plirtl.exe with govax's own
// assembler and linker (internal/plirtl/build, over internal/rtlbuild),
// and a test checks that the committed image is what the sources build.
//
// The image is embedded in govax, so it is always there: when the image
// activator (RUN) and LINK look for the shareable image PLIGRTL, they
// look in the usual places first (a logical name PLIGRTL, SYS$SHARE,
// the host library directory) and take this one last
// (internal/builtinimage). So someone changing the library can build their
// own with MACRO and LINK/SHAREABLE and DEFINE PLIGRTL to it.
package plirtl

import (
	"io/fs"
	"strings"
)

//go:generate go run ./mkplirtl

// Name is the image's name, as a program's list of shareable images names
// it.
const Name = "PLIGRTL"

// Files holds the library's sources (mar/*.mar and plirtl.opt) and the
// built image (plirtl.exe).
//
// Which build embeds them, and how, is embed_files.go's and
// embed_zip.go's (internal/embedzip).
var Files fs.FS = files

// The files' names in Files. On the system volume (internal/sysvol) the
// options file and the image are named for the image, PLIGRTL.OPT and
// PLIGRTL.EXE.
const (
	OptionsFile = "plirtl.opt"
	ImageFile   = "plirtl.exe"
	SourceDir   = "mar"
)

// image is the embedded image's contents.
var image = mustRead(ImageFile)

// Image returns the embedded PLIGRTL.EXE's contents, and true, if
// name is PLIGRTL (in any case). The bytes are shared: the caller
// must not change them.
func Image(name string) ([]byte, bool) {
	if !strings.EqualFold(strings.TrimSpace(name), Name) {
		return nil, false
	}

	return image, true
}

// mustRead reads one of the embedded files, which is there by
// construction.
func mustRead(name string) []byte {
	data, err := fs.ReadFile(Files, name)
	if err != nil {
		panic("plirtl: " + err.Error())
	}

	return data
}
