package machine

import (
	"strings"
	"sync"

	"github.com/tucats/govax/internal/dbgsym"
	"github.com/tucats/govax/internal/rtlimage"
)

// What the debugger knows of a run-time library image (docs/planning/
// PHASE-175 - RTL images.md, subtask 12; testdata/rtl175's D01 to D03).
//
// VMS's debugger starts with the main image's symbols "set" and no
// other's. SET IMAGE name makes name the current image: its symbols are
// the ones names resolve to, and the main image's no longer are. A
// library linked without debug symbols (LIBRTL.EXE, MTHRTL.EXE) has only
// its global symbol table, so once it is set its routines and data are
// known by name (SET BREAK MTH$SQRT, SHOW SYMBOL/ADDRESS LIB$MOVC3), and
// before that they aren't (%DEBUG-E-NOSYMBOL).
//
// SHOW CALLS names a frame in an image whose symbols aren't set by the
// image alone, SHARE$name, with the routine and line blank and a rel PC
// of 0; and a frame of the current library at one of its GST's routines
// by the routine, its rel PC from the routine's address:
//
//	 SHARE$MTHRTL    MTH$SQRT                             00000002         00041EA2
//	 SHARE$TB175D                                         00000000         00000968

// currentImageName is the image the focused debugger session's SET
// IMAGE named, "" for the main image, and true; or false when no
// session tells (the console's own commands, with no debugger), which
// govax treats as every image's symbols being set, as before Phase 175.
func (m *Machine) currentImageName() (string, bool) {
	h := m.focusedHooks()
	if h.Image == nil {
		return "", false
	}

	return h.Image(), true
}

// imageSet reports whether icb's symbols are set: with no session
// telling, every image's that has them; once SET IMAGE named an image,
// that image's alone; and before then, every image's with debug symbols
// (the main image, and a shareable image of the user's linked /DEBUG),
// as govax's debugger has always shown them.
func (m *Machine) imageSet(icb *ICB) bool {
	name, told := m.currentImageName()
	if !told || name == "" {
		return icb.Debug != nil
	}

	return strings.EqualFold(imageDisplayName(icb.File), name)
}

// currentLibrary is the image SET IMAGE made current when it has no
// debug symbols of its own, only its global symbol table (a run-time
// library), or nil.
func (m *Machine) currentLibrary() *ICB {
	name, told := m.currentImageName()
	if !told || name == "" {
		return nil
	}

	for _, icb := range m.debugImages().ICBList {
		if icb.Debug == nil && icb.Flags&icbMain == 0 && strings.EqualFold(imageDisplayName(icb.File), name) {
			return icb
		}
	}

	return nil
}

// imageAt is the loaded image whose pages hold pc, or nil. An image the
// shims stand for has no pages.
func (m *Machine) imageAt(pc uint32) *ICB {
	for _, icb := range m.debugImages().ICBList {
		if icb.End > icb.Base && pc >= imageLow(icb) && pc <= icb.End {
			return icb
		}
	}

	return nil
}

// libraryGlobals is the global symbol table of icb, a shareable image
// with no debug symbols, read from its file the first time it's asked
// for and kept with the image (nil if it can't be read, or for the main
// image). Its routines' and data's values are their addresses where the
// image is loaded.
func (m *Machine) libraryGlobals(icb *ICB) *dbgsym.Program {
	// An image with no file found for it (one a test made up) has no
	// table to read.
	if icb == nil || icb.Flags&icbMain != 0 || icb.End <= icb.Base ||
		(icb.source.Builtin == nil && icb.source.Location.Name == "") {
		return nil
	}

	icb.globalsOnce.Do(func() {
		data, _, err := m.debugImages().readShareable(icb.source)
		if err != nil {
			return
		}

		if p, err := dbgsym.ReadGlobals(data, icb.Base); err == nil {
			icb.globals = p
		}
	})

	return icb.globals
}

// ImageGlobals is the global symbol table of a loaded shareable image
// with no debug symbols (img.Program is nil), for SHOW SYMBOL once SET
// IMAGE has made it current; nil for any other image.
func (m *Machine) ImageGlobals(img ImageInfo) *dbgsym.Program {
	if img.Program != nil || img.icb == nil {
		return nil
	}

	return m.libraryGlobals(img.icb)
}

// libraryLookup is name's value in the current library's global symbol
// table, if SET IMAGE has made one current and it has the name.
func (m *Machine) libraryLookup(name string) (uint32, bool) {
	g := m.libraryGlobals(m.currentLibrary())
	if g == nil || g.Globals == nil || strings.Contains(name, `\`) {
		return 0, false
	}

	s, ok := g.Globals.Get(name)
	if !ok {
		return 0, false
	}

	return s.Value, true
}

// libraryEntryAt is the routine of the current library whose entry is
// at addr (a CALL entry point in its global symbol table), if any.
func (m *Machine) libraryEntryAt(addr uint32) (string, bool) {
	icb := m.currentLibrary()
	if icb == nil || addr < icb.Base || addr > icb.End {
		return "", false
	}

	g := m.libraryGlobals(icb)
	if g == nil || g.Globals == nil {
		return "", false
	}

	for _, name := range g.GlobalOrder {
		if s, ok := g.Globals.Get(name); ok && s.IsEntry() && s.Value == addr {
			return s.Name, true
		}
	}

	return "", false
}

// vectorSlot is the size of a transfer vector entry: SHOW CALLS names a
// frame by the library routine whose entry its PC is in (MTH$SQRT's,
// at its JMP past the mask, rel PC 2), and by no routine past the
// vector, where the GST names nothing (testdata/rtl175's D02).
// Unconfirmed: how far past an entry VMS's debugger would still name it.
const vectorSlot = 8

// libraryRoutineAt is the current library's routine whose vector entry
// holds pc, and pc's offset from it.
func (m *Machine) libraryRoutineAt(icb *ICB, pc uint32) (string, uint32, bool) {
	if icb == nil || icb != m.currentLibrary() {
		return "", 0, false
	}

	g := m.libraryGlobals(icb)
	if g == nil || g.Globals == nil {
		return "", 0, false
	}

	for _, name := range g.GlobalOrder {
		s, ok := g.Globals.Get(name)
		if ok && s.IsEntry() && pc >= s.Value && pc < s.Value+vectorSlot {
			return s.Name, pc - s.Value, true
		}
	}

	return "", 0, false
}

// libraryLocation names pc as a debugger session does in an image whose
// symbols aren't set, or a library with no debug symbols: the current
// library's routine whose entry is at pc, else the image and pc's offset
// from its lowest address, SHARE$LIBRTL+11EDE (testdata/rtl175's D01;
// "preceding SHARE$MTHRTL+2208" in D02, MTHRTL set but its GST naming
// nothing there). false elsewhere, and outside a debugger session.
func (m *Machine) libraryLocation(pc uint32, radix int) (string, bool) {
	if _, told := m.currentImageName(); !told {
		return "", false
	}

	if name, ok := m.libraryEntryAt(pc); ok {
		return name, true
	}

	icb := m.imageAt(pc)
	if icb == nil || (icb.Debug != nil && m.imageSet(icb)) {
		return "", false
	}

	return "SHARE$" + imageDisplayName(icb.File) + dbgsym.Offset(pc-imageLow(icb), radix), true
}

// hiddenNames are the names the console's own symbol table gives the
// run-time library images' routines and data (EnsureShims' stubs and
// kernel.asm's routines in system space, for the console's programs):
// a program's debugger session doesn't see them there, since VMS's
// debugger knows a library's names only from the library, once SET IMAGE
// sets it.
var (
	hiddenOnce  sync.Once
	hiddenNames map[string]bool
)

// HiddenFromDebugger reports whether name, in the console's symbol
// table, is one a program's debugger session doesn't see there: a
// routine or table of one of the run-time library images.
func (m *Machine) HiddenFromDebugger(name string) bool {
	if _, told := m.currentImageName(); !told {
		return false
	}

	hiddenOnce.Do(func() {
		hiddenNames = map[string]bool{}

		for _, e := range ShimTable {
			if _, ok := rtlimage.Find(e.Library); ok {
				hiddenNames[strings.ToUpper(e.Name)] = true
			}
		}
	})

	return hiddenNames[strings.ToUpper(name)]
}
