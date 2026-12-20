// Package build makes FTNRTL.EXE from its sources (internal/ftnrtl): it
// assembles each MACRO module and links them into a shareable image, as
// these commands would:
//
//	$ MACRO FTN_VECTOR
//	$ MACRO FTN_CONTROL
//	  ... each module FTNRTL.OPT names ...
//	$ LINK/SHAREABLE=FTNRTL/NOSYSLIB FTNRTL/OPTIONS
//
// The work is internal/rtlbuild's, which PLIGRTL's build shares; this
// package says where FTNRTL's sources are and the time its builds record.
package build

import (
	"io/fs"
	"time"

	"github.com/tucats/govax/internal/ftnrtl"
	"github.com/tucats/govax/internal/rtlbuild"
)

// library is FTNRTL's sources, laid out as internal/ftnrtl's Files are.
// The time is each module's creation time and the link time, fixed so the
// same sources always make the same image.
var library = rtlbuild.Library{
	Name:        ftnrtl.Name,
	OptionsFile: ftnrtl.OptionsFile,
	SourceDir:   ftnrtl.SourceDir,
	Time:        time.Date(2026, time.October, 29, 0, 0, 0, 0, time.UTC),
}

// Build builds FTNRTL.EXE from the sources in fsys (laid out as
// internal/ftnrtl's Files are) and returns the image, naming the
// assembler and linker with govax's version ("" for none).
func Build(fsys fs.FS, version string) ([]byte, error) {
	return rtlbuild.Build(fsys, library, version)
}
