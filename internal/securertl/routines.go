package securertl

import (
	"fmt"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/librtl"
)

// Library is the name of the shareable image these routines stand for, as a
// program's image names it and SHIM$<library>_<offset> spells it.
const Library = "SECURESHR"

// codeBase is the XFC$SHIM code of the transfer vector's offset 0: a code is
// codeBase plus the entry's offset, 6000 to 6120, above LBRSHR's (5000 on)
// and below the image activator's stubs for other libraries (machine's
// unresolvedCodeBase, 10000).
const codeBase = 6000

// entry is one entry of SECURESHR's transfer vector, at its offset.
type entry struct {
	name   string
	offset uint32
	fn     corevms.ShimFunc // nil: a service govax lacks, NOTIMPL
}

// entries are the transfer vector's entries, VMS 7.1's 38, at their
// offsets. The four govax carries out first came from what a program
// linked against VMS 7.1's SECURESHR holds (testdata/prot93/vax/round3's
// SEC93.EXE, whose fixup vector gave $FORMAT_ACL %X48, $PARSE_ACL %X50,
// $CHANGE_ACL %X58, and $CHECK_ACCESS %X78); the rest, and the four
// again, from the image's global symbol table (docs/planning/PHASE-175 -
// RTL images.md, A.6). A program linked by govax's LINK gets these
// offsets, and one VMS's LINK made runs the same routines; one that
// calls a service govax lacks ($GETUAI) links, and the call signals
// NOTIMPL, naming the service.
var entries = []entry{
	{name: "SYS$ADD_HOLDER", offset: 0x0},
	{name: "SYS$ADD_IDENT", offset: 0x8},
	{name: "SYS$CREATE_RDB", offset: 0x10},
	{name: "SYS$FIND_HELD", offset: 0x18},
	{name: "SYS$FIND_HOLDER", offset: 0x20},
	{name: "SYS$MOD_HOLDER", offset: 0x28},
	{name: "SYS$MOD_IDENT", offset: 0x30},
	{name: "SYS$REM_HOLDER", offset: 0x38},
	{name: "SYS$REM_IDENT", offset: 0x40},
	{name: "SYS$FORMAT_ACL", offset: 0x48, fn: formatACL},
	{name: "SYS$PARSE_ACL", offset: 0x50, fn: parseACL},
	{name: "SYS$CHANGE_ACL", offset: 0x58, fn: changeACL},
	{name: "SYS$FORMAT_CLASS", offset: 0x60},
	{name: "SYS$PARSE_CLASS", offset: 0x68},
	{name: "SYS$CHANGE_CLASS", offset: 0x70},
	{name: "SYS$CHECK_ACCESS", offset: 0x78, fn: checkAccess},
	{name: "SYS$GETUAI", offset: 0x80},
	{name: "SYS$SETUAI", offset: 0x88},
	{name: "SYS$FORMAT_AUDIT", offset: 0x90},
	{name: "SYS$CREATE_USER_PROFILE", offset: 0x98},
	{name: "SYS$ADD_PROXY", offset: 0xA0},
	{name: "SYS$DELETE_PROXY", offset: 0xA8},
	{name: "SYS$DISPLAY_PROXY", offset: 0xB0},
	{name: "SYS$VERIFY_PROXY", offset: 0xB8},
	{name: "SYS$CREATE_PROXY", offset: 0xC0},
	{name: "SYS$SCAN_INTRUSION", offset: 0xC8},
	{name: "SYS$DELETE_INTRUSION", offset: 0xD0},
	{name: "SYS$SHOW_INTRUSION", offset: 0xD8},
	{name: "SYS$SEND_SECSRV_MESSAGE", offset: 0xE0},
	{name: "SYS$PERSONA_CREATE", offset: 0xE8},
	{name: "SYS$PERSONA_ASSUME", offset: 0xF0},
	{name: "SYS$PERSONA_DELETE", offset: 0xF8},
	{name: "SYS$AUTHENTICATE", offset: 0x100},
	{name: "SYS$AUTHENTICATEW", offset: 0x108},
	{name: "SYS$LOGON", offset: 0x110},
	{name: "SYS$LOGONW", offset: 0x118},
	{name: "SYS$SET_PASSWORD", offset: 0x120},
	{name: "SYS$SET_PASSWORDW", offset: 0x128},
}

// Register installs every entry's routine in t, NOTIMPL for an entry with
// none. The machine does this for each new System.
func Register(t *corevms.ShimTable) {
	for _, e := range entries {
		fn := e.fn
		if fn == nil {
			fn = librtl.NotImplemented(e.name)
		}

		t.Register(codeBase+e.offset, e.name, fn)
	}
}

// Links are the transfer vector's entries as corevms.ShimLinks, for their
// stubs.
func Links() []corevms.ShimLink {
	links := make([]corevms.ShimLink, len(entries))

	for i, e := range entries {
		links[i] = corevms.ShimLink{Name: e.name, Library: Library, Offset: e.offset, Code: codeBase + e.offset}
	}

	return links
}

// Code returns the XFC$SHIM code of name's stub, for the tests; it panics
// for a name that isn't an entry.
func Code(name string) uint32 {
	for _, e := range entries {
		if e.name == name {
			return codeBase + e.offset
		}
	}

	panic(fmt.Sprintf("securertl: %s is not in %s's transfer vector", name, Library))
}

// arg is argument i of a call, 0 if the call had fewer.
func arg(argv []uint32, i int) uint32 {
	if i < len(argv) {
		return argv[i]
	}

	return 0
}
