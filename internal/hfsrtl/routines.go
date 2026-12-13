package hfsrtl

import (
	"fmt"

	"github.com/tucats/govax/internal/corevms"
)

// Library is the name of the shareable image these routines stand for, as a
// program's image names it and SHIM$<library>_<offset> spells it.
const Library = "HFSRTL"

// codeBase is the XFC$SHIM code of the transfer vector's offset 0: a code
// is codeBase plus the entry's offset, from 7000, above SECURESHR's (6000
// on) and below the image activator's stubs for other libraries
// (machine's unresolvedCodeBase, 10000).
const codeBase = 7000

// entrySize is the distance between the vector's entries.
const entrySize = 8

// entry is one entry of HFSRTL's transfer vector.
type entry struct {
	name string
	fn   corevms.ShimFunc
}

// entries are HFSRTL's transfer vector, in offset order: entry i is at
// offset i*entrySize. The vector is govax's own, and only ever grows at its
// end: an entry is never moved or removed, so a program linked against it
// today runs on every later govax (D.3). HFSRTL.EXE, built from MACRO
// sources with the same vector (internal/rtlimage's hfs_*.mar), raises its
// GSMATCH minor id with each new entry, so a program linked against a later
// govax's entry, run on an earlier one, is refused at activation
// (SS$_SHRIDMISMAT) rather than calling past the vector's end
// (docs/planning/PHASE-175 - RTL images.md, subtask 10).
var entries = []entry{
	{"HFS$IS_HOST_FILE", isHostFile},
	{"HFS$PARSE", parse},
	{"HFS$OPEN", open},
	{"HFS$CLOSE", closeFile},
	{"HFS$GET_RECORD", getRecord},
	{"HFS$PUT_RECORD", putRecord},
	{"HFS$READ", read},
	{"HFS$WRITE", write},
	{"HFS$READ_BLOCK", readBlock},
	{"HFS$WRITE_BLOCK", writeBlock},
	{"HFS$GET_POSITION", getPosition},
	{"HFS$SET_POSITION", setPosition},
	{"HFS$FLUSH", flush},
	{"HFS$GET_ATTRIBUTES", getAttributes},
	{"HFS$DELETE", deleteFile},
	{"HFS$RENAME", rename},
	{"HFS$CREATE_DIRECTORY", createDirectory},
	{"HFS$SEARCH", search},
	{"HFS$SEARCH_END", searchEnd},
	{"HFS$GET_ERROR", getError},
}

// Register installs every entry's routine in t. The machine does this for
// each new System.
func Register(t *corevms.ShimTable) {
	for i, e := range entries {
		t.Register(codeBase+uint32(i*entrySize), e.name, e.fn)
	}
}

// Links are the transfer vector's entries as corevms.ShimLinks, for their
// stubs and for LINK's symbols.
func Links() []corevms.ShimLink {
	links := make([]corevms.ShimLink, len(entries))

	for i, e := range entries {
		offset := uint32(i * entrySize)
		links[i] = corevms.ShimLink{Name: e.name, Library: Library, Offset: offset, Code: codeBase + offset}
	}

	return links
}

// Code returns the XFC$SHIM code of name's stub, for the tests; it panics
// for a name that isn't an entry.
func Code(name string) uint32 {
	for i, e := range entries {
		if e.name == name {
			return codeBase + uint32(i*entrySize)
		}
	}

	panic(fmt.Sprintf("hfsrtl: %s is not in %s's transfer vector", name, Library))
}

// arg is argument i of a call, 0 if the call had fewer: an omitted
// optional argument is the same as a 0 address.
func arg(argv []uint32, i int) uint32 {
	if i < len(argv) {
		return argv[i]
	}

	return 0
}
