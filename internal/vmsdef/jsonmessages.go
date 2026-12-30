package vmsdef

// JSON is the facility of JSONRTL, the JSON library of govax
// (docs/planning/PHASE-213 - JSON library.md, Decision 21). The library
// returns a VMS condition where one says what happened: SS$_NORMAL,
// LIB$_STRTRU for a result that did not fit, LIB$_INSVIRMEM, an RMS
// condition for a file. The conditions here are for what only a JSON
// library can report.
//
// The facility number is 0xFF9, the next number below the ones that govax
// already uses (GovaxFacility 0xFFF down to DiskqFacility 0xFFA). It has
// STS$V_CUST_DEF set, the range that DIGITAL left for other software, so
// that no condition of any VMS version can have one of these values. Each
// condition is facility-specific (bit 15).
//
// The text of each condition is not here. It is in JSONMSG.MSG, the
// library's message source file (internal/jsonrtl/src), which the
// Message utility compiles and the build links into JSONRTL.EXE: a
// program that uses the library has the messages with it, as on VMS
// (docs/planning/PHASE-214 - message utility.md). internal/jsonrtl's
// TestConstantsMatchSource holds the constants below to the source.
const JSONFacility = 0xFF9

// The conditions of JSONRTL. Every one has its low bit clear, so a caller
// that tests the low bit of a status takes each as a failure.
//
// JSONNoMember is a warning, not an error, because a missing member is an
// answer that a caller expects, as STR$_NOMATCH is.
const (
	JSONSyntax    = JSONFacility<<16 | 1<<15 | 1<<3 | 2 // JSON-E-SYNTAX
	JSONInvItem   = JSONFacility<<16 | 1<<15 | 2<<3 | 2 // JSON-E-INVITEM
	JSONWrongType = JSONFacility<<16 | 1<<15 | 3<<3 | 2 // JSON-E-WRONGTYPE
	JSONBadIndex  = JSONFacility<<16 | 1<<15 | 4<<3 | 2 // JSON-E-BADINDEX
	JSONNoMember  = JSONFacility<<16 | 1<<15 | 5<<3     // JSON-W-NOMEMBER (severity 0)
	JSONNumRange  = JSONFacility<<16 | 1<<15 | 6<<3 | 2 // JSON-E-NUMRANGE
)
