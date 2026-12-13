// Package builtinimage is the table of the shareable images built into
// govax (docs/planning/PHASE-119 - PLI support.md, Decision 14): the
// run-time libraries of govax's own compilers, FTNRTL.EXE for FORTRAN and
// PLIGRTL.EXE for PL/I, and DCLSHR.EXE, the routines of DCL commands
// written as programs (docs/planning/PHASE-154 - native TYPE.md, D.4), so
// that SYS$SYSTEM:TYPE.EXE, which uses it, runs even when
// SYS$SHARE:DCLSHR.EXE is missing.
//
// Each library is a shareable image committed in its own package
// (internal/ftnrtl, internal/plirtl, internal/dclshr), which embeds it:
// the run-time libraries are written in MACRO-32, DCLSHR in PL/I.
// Two parts of govax need to find them:
//
//   - the image activator (RUN), through rms.ImageLocator's Builtin, its
//     last place to look for a shareable image a program names, after a
//     logical name, SYS$SHARE, and the host library directory;
//   - LINK, which resolves a routine's name from a library's global
//     symbol table without an options file naming the library, asking a
//     library only about names with its Prefix (FTN$ for FTNRTL), so a
//     link that uses neither library is as it would be without them.
//
// Both read this one table, so a new library is a new row here and
// nothing else in the locator or LINK changes.
//
// The run-time library images VMS keeps in SYS$SHARE (LIBRTL.EXE,
// MTHRTL.EXE, ...; internal/rtlimage, docs/planning/PHASE-175 - RTL
// images.md) are built in too, for a run with no system volume: Find
// gives them to the locator. LINK finds their symbols as it finds VMS's
// (dclcmd's GovaxSymbols, or the file), not by a prefix here.
package builtinimage

import (
	"strings"

	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/ftnrtl"
	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/rtlimage"
)

// Image is one shareable image built into govax.
type Image struct {
	// Name is the image's name, as a program's list of shareable images
	// names it (FTNRTL).
	Name string

	// Prefix starts every routine's name the image defines (FTN$): LINK
	// asks the image about a name only if it starts with it.
	Prefix string

	// Bytes returns the image's contents. They are shared: the caller
	// must not change them.
	Bytes func() []byte
}

// Images are the shareable images built into govax, in the order LINK
// asks them about a name.
var Images = []Image{
	{Name: ftnrtl.Name, Prefix: "FTN$", Bytes: func() []byte { data, _ := ftnrtl.Image(ftnrtl.Name); return data }},
	{Name: plirtl.Name, Prefix: "PLIG$", Bytes: func() []byte { data, _ := plirtl.Image(plirtl.Name); return data }},
	{Name: dclshr.Name, Prefix: "DCL$", Bytes: func() []byte { data, _ := dclshr.Image(dclshr.Name); return data }},
}

// Find returns the contents of the built-in image name (in any case), and
// true, or false if govax carries no image of that name: one of Images,
// or a run-time library image (internal/rtlimage). It is a shareable
// image locator's last place to look (rms.ImageLocator.Builtin).
func Find(name string) ([]byte, bool) {
	name = strings.TrimSpace(name)

	for _, image := range Images {
		if strings.EqualFold(name, image.Name) {
			return image.Bytes(), true
		}
	}

	return rtlimage.Image(name)
}
