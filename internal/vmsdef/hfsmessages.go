package vmsdef

// HFS is govax's host file system facility (docs/planning/PHASE-156 - host
// file system library.md, D.10): the conditions of the HFS$ routines, a VAX
// program's way to the host's files. A failure that means what an RMS
// condition means is that RMS condition (RMS$_FNF for a host file that
// isn't there), so a program, govax's commands, and VMS's logs all show
// the same message. HFS's own conditions are for what RMS has no condition
// for.
//
// The facility number is 0xFFE, the one below govax's own (GovaxFacility,
// 0xFFF): a number with STS$V_CUST_DEF set, which DIGITAL left for
// software other than its own, so no VMS version's condition can be one
// of these. Each is facility-specific (bit 15).
const HFSFacility = 0xFFE

// HFS's own conditions.
//
//   - HFSHostFile and HFSNotHostFile are HFS$IS_HOST_FILE's answers, a
//     success and a warning, so a program may test the low bit as it
//     tests STR$MATCH_WILD's STR$_MATCH and STR$_NOMATCH.
//   - HFSIsDir is a file operation on a host directory (opening one,
//     deleting one as a file): RMS has no condition that says so.
const (
	HFSHostFile    = HFSFacility<<16 | 1<<15 | 1<<3 | 1 // HFS-S-HOSTFILE
	HFSNotHostFile = HFSFacility<<16 | 1<<15 | 2<<3     // HFS-W-NOTHOSTFILE (severity 0)
	HFSIsDir       = HFSFacility<<16 | 1<<15 | 3<<3 | 2 // HFS-E-ISDIR
)

// The text of each condition is not here. It is in HFSMSG.MSG, the
// library's message source file (internal/rtlimage/src), which the
// Message utility compiles and the build links into HFSRTL.EXE: a
// program that uses the library has the messages with it, as on VMS
// (docs/planning/PHASE-214 - message utility.md). Go code that reports
// one of these conditions gets the text from the same compiled section
// (package libmsg). internal/libmsg's TestConstantsMatchSource holds the
// constants above to the source.
