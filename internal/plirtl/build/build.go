// Package build makes PLIGRTL.EXE from its sources (internal/plirtl):
// it assembles each MACRO module and links them into a shareable image, as
// these commands would:
//
//	$ MACRO PLIRTL_VECTOR
//	$ MACRO PLIRTL_CONTROL
//	  ... each module PLIGRTL.OPT names ...
//	$ LINK/SHAREABLE=PLIGRTL/NOSYSLIB PLIGRTL/OPTIONS
//
// The work is internal/rtlbuild's, which FTNRTL's build shares; this
// package says where the library's sources are and the time its builds
// record.
package build

import (
	"io/fs"
	"time"

	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/rtlbuild"
)

// library is PLIGRTL's sources, laid out as internal/plirtl's Files
// are. The time is each module's creation time and the link time, fixed
// so the same sources always make the same image.
var library = rtlbuild.Library{
	Name:        plirtl.Name,
	OptionsFile: plirtl.OptionsFile,
	SourceDir:   plirtl.SourceDir,
	Time:        time.Date(2026, time.November, 30, 0, 0, 0, 0, time.UTC),
}

// Build builds PLIGRTL.EXE from the sources in fsys (laid out as
// internal/plirtl's Files are) and returns the image, naming the
// assembler and linker with govax's version ("" for none).
func Build(fsys fs.FS, version string) ([]byte, error) {
	return rtlbuild.Build(fsys, library, version)
}
