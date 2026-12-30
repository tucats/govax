package vmsdef

// JSONRTL's definitions (docs/planning/PHASE-213 - JSON library.md,
// Decision 20). JSONRTL is the JSON library of govax, a shareable image
// written in MACRO-32 (internal/jsonrtl). A program calls JSON$PARSE and
// then asks about the parsed items one at a time. VMS has no such library,
// so every name here is govax's own.
//
// The library's sources define the same names themselves, in the macro
// $JSONDEF of their own macro file (internal/jsonrtl/src/jsonmac.mar), so
// that the source directory builds without the system macro library of
// govax. The names here are for everything else: $JSONDEF in the system
// macro library, in FORSYSDEF.TLB, and in PLIGSYSDEF.TLB, LINK, and
// $GETMSG. The test TestDefinitionsAgree in internal/jsonrtl/build fails
// when the two differ.

// The type of a JSON item, which JSON$TYPE returns.
const (
	JSONKInvalid = 0 // JSON$K_INVALID: the handle is not an item
	JSONKInteger = 1 // JSON$K_INTEGER: a number that is a 32-bit integer
	JSONKString  = 2 // JSON$K_STRING
	JSONKBoolean = 3 // JSON$K_BOOLEAN: true or false
	JSONKArray   = 4 // JSON$K_ARRAY
	JSONKObject  = 5 // JSON$K_OBJECT
	JSONKNull    = 6 // JSON$K_NULL
	JSONKReal    = 7 // JSON$K_REAL: any number that is not a JSON$K_INTEGER
)

// JSONDefinitions are the JSON$ constants and conditions by name, for the
// definitions that a program includes.
var JSONDefinitions = map[string]uint32{
	"JSON$K_INVALID": JSONKInvalid, "JSON$K_INTEGER": JSONKInteger, "JSON$K_STRING": JSONKString,
	"JSON$K_BOOLEAN": JSONKBoolean, "JSON$K_ARRAY": JSONKArray, "JSON$K_OBJECT": JSONKObject,
	"JSON$K_NULL": JSONKNull, "JSON$K_REAL": JSONKReal,

	"JSON$_SYNTAX": JSONSyntax, "JSON$_INVITEM": JSONInvItem, "JSON$_WRONGTYPE": JSONWrongType,
	"JSON$_BADINDEX": JSONBadIndex, "JSON$_NOMEMBER": JSONNoMember, "JSON$_NUMRANGE": JSONNumRange,
	"JSON$_FACILITY": JSONFacility,
}

// JSONRoutines are the routines of JSONRTL, in the order of its transfer
// vector, for the declarations that the compilers supply: the FORTRAN
// module $JSONDEF declares each one an INTEGER*4 function, and PL/I has a
// module with the ENTRY declaration of each (internal/pli/sysdef).
// TestImage in internal/jsonrtl/build holds the image to this list.
var JSONRoutines = []string{
	"JSON$PARSE", "JSON$FREE", "JSON$TYPE", "JSON$INTEGER", "JSON$STRING", "JSON$BOOLEAN",
	"JSON$ELEMENT", "JSON$MEMBER", "JSON$COUNT", "JSON$KEY", "JSON$REAL", "JSON$PARSE_FILE",
}
