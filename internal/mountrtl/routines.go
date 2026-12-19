package mountrtl

import (
	"fmt"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/librtl"
)

// The names of the two shareable images these routines stand for, as a
// program's image names them and SHIM$<library>_<offset> spells them.
const (
	MountLibrary    = "MOUNTSHR"
	DismountLibrary = "DISMNTSHR"
)

// The XFC$SHIM codes of each image's offset 0: a code is its image's base
// plus the entry's offset, above HFSRTL's (7000 on) and below the image
// activator's stubs for other libraries (machine's unresolvedCodeBase,
// 10000).
const (
	mountCodeBase    = 8000
	dismountCodeBase = 8500
)

// entry is one entry of an image's transfer vector, at its offset.
type entry struct {
	library string
	name    string
	offset  uint32
	fn      corevms.ShimFunc // nil: not carried out, NOTIMPL
}

// codeBase is e's image's first code.
func (e entry) codeBase() uint32 {
	if e.library == DismountLibrary {
		return dismountCodeBase
	}

	return mountCodeBase
}

// code is e's XFC$SHIM code.
func (e entry) code() uint32 { return e.codeBase() + e.offset }

// entries are the two images' transfer vectors, VMS 7.1's (the images'
// global symbol tables, docs/planning/PHASE-193 - mount services.md,
// A.1): MOUNTSHR's SYS$MOUNT at ^X0 and SYS$VMOUNT at ^X8, DISMNTSHR's
// SYS$DISMOU at ^X0. A program linked by govax's LINK gets these
// offsets, and one VMS's LINK made runs the same routines. MOUNTSHR's
// ^X10 on are govax's own, after VMS's slots: GOVAX$MOUNT_CONTAINER,
// MOUNT/CONTAINER's way in (container.go).
var entries = []entry{
	{library: MountLibrary, name: "SYS$MOUNT", offset: 0x0, fn: mount},
	{library: MountLibrary, name: "SYS$VMOUNT", offset: 0x8},
	{library: MountLibrary, name: "GOVAX$MOUNT_CONTAINER", offset: 0x10, fn: mountContainer},
	{library: DismountLibrary, name: "SYS$DISMOU", offset: 0x0, fn: dismount},
}

// Register adds every entry's routine to t under its code; an entry govax
// doesn't carry out signals NOTIMPL, naming its service.
func Register(t *corevms.ShimTable) {
	for _, e := range entries {
		fn := e.fn
		if fn == nil {
			fn = librtl.NotImplemented(e.name)
		}

		t.Register(e.code(), e.name, fn)
	}
}

// Links are the transfer vectors' entries as corevms.ShimLinks, for their
// stubs.
func Links() []corevms.ShimLink {
	links := make([]corevms.ShimLink, len(entries))

	for i, e := range entries {
		links[i] = corevms.ShimLink{Name: e.name, Library: e.library, Offset: e.offset, Code: e.code()}
	}

	return links
}

// Code returns the XFC$SHIM code of name's stub, for the tests; it panics
// for a name that isn't an entry.
func Code(name string) uint32 {
	for _, e := range entries {
		if e.name == name {
			return e.code()
		}
	}

	panic(fmt.Sprintf("mountrtl: %s is in neither %s's nor %s's transfer vector", name, MountLibrary, DismountLibrary))
}
