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
// govax has no MESSAGE utility, and its images carry no message sections,
// so the texts are here, where $GETMSG finds them.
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

// jsonMessages are the messages of the JSON facility, keyed as Messages
// is, without the severity bits.
var jsonMessages = map[uint32]Message{
	JSONSyntax & messageKeyMask:    {Facility: "JSON", Ident: "SYNTAX", Text: "text is not valid JSON"},
	JSONInvItem & messageKeyMask:   {Facility: "JSON", Ident: "INVITEM", Text: "invalid JSON item"},
	JSONWrongType & messageKeyMask: {Facility: "JSON", Ident: "WRONGTYPE", Text: "JSON item is not of the requested type"},
	JSONBadIndex & messageKeyMask:  {Facility: "JSON", Ident: "BADINDEX", Text: "index is outside the array or object"},
	JSONNoMember & messageKeyMask:  {Facility: "JSON", Ident: "NOMEMBER", Text: "object has no member with that key"},
	JSONNumRange & messageKeyMask:  {Facility: "JSON", Ident: "NUMRANGE", Text: "number is outside the range of the requested type"},
}
