package vmsdef

// The Command Definition Utility's condition values and messages
// (docs/planning/PHASE-142 - DCL API support.md, Part B's B.7), as VMS
// 7.1's SET COMMAND wrote them and left them in $STATUS in the phase's
// probe (testdata/cli142/vax). The facility is 17 (%X11), CDU.
//
// VMS's F$MESSAGE knew none of CDU's own messages ("%CDU-E-NOMSG, Message
// number 1011804A"): their texts are in the utility, not the system
// message file. So they aren't in LookupMessage's tables, and govax's
// F$MESSAGE answers as VMS's did; SET COMMAND writes their texts itself
// (CDUMessages). The shared ones (OPENIN) F$MESSAGE did know, through
// sharedMessage, once the facility has its name (otherFacilities).
const CDUFacility = 17

// CDU's statuses, as $STATUS showed them less STS$M_INHIB_MSG (bit 28),
// which every one VMS left had set: the utility had written its message.
// CDUSuccess's identifier wasn't seen; it has no message either.
const (
	CDUSuccess     = 0x00118009 // %CDU-S: the table was changed
	CDUNoSuchVerb  = 0x00118028 // %CDU-W-NOSUCHVERB
	CDUMissQuote   = 0x0011803A // %CDU-E-MISSQUOTE
	CDUSymTooLong  = 0x00118042 // %CDU-E-SYMTOOLONG (round 2)
	CDUInvItem     = 0x0011804A // %CDU-E-INVITEM
	CDUDupDef      = 0x0011806A // %CDU-E-DUPDEF
	CDUConfRoutImg = 0x0011807A // %CDU-E-CONFROUTIMG (round 2)
	CDUInvParm     = 0x001180AA // %CDU-E-INVPARM
	CDUConfDefReq  = 0x00118132 // %CDU-E-CONFDEFREQ
	CDUInvType     = 0x00118152 // %CDU-E-INVTYPE
	CDUUndefSyntax = 0x00118162 // %CDU-E-UNDEFSYNTAX
	CDUUndefType   = 0x0011816A // %CDU-E-UNDEFTYPE
	CDUInvReqParm  = 0x00118182 // %CDU-E-INVREQPARM
	CDURoutReq     = 0x0011818A // %CDU-E-ROUTREQ
	CDUInvRout     = 0x00118192 // %CDU-E-INVROUT
	CDUPathUnres   = 0x001181A2 // %CDU-E-PATHUNRES (round 2)
	CDUOpenIn      = 0x0011109A // %CDU-E-OPENIN (SHR$_OPENIN); F for /TABLE's file
)

// CDUMessages are the texts of CDU's messages, by identifier, as VMS 7.1
// wrote them, each a $FAO control string. The "Line n:" some begin with
// is the line of the definition they're about; the others follow the
// source line they're about (dcl.CDUMessage).
var CDUMessages = map[string]string{
	"NOSUCHVERB":  "The CLI table does not contain verb name !AS",
	"MISSQUOTE":   "Quoted string not terminated before end-of-line",
	"INVITEM":     `Invalid item "!AS" encountered.  Some text will be skipped`,
	"DUPDEF":      "Duplicate definition of !AS encountered",
	"INVPARM":     "Parameter identifiers must be in the form Pn",
	"CONFDEFREQ":  "Only one DEFAULT or REQUIRED clause is allowed",
	"INVTYPE":     "Built-in type !AS is not defined",
	"UNDEFSYNTAX": "Line !UL: Syntax !AS is not defined",
	"UNDEFTYPE":   "Line !UL: Type !AS is not defined",
	"INVREQPARM":  "Line !UL: All required parameters must precede optional ones",
	"ROUTREQ":     "Line !UL: A ROUTINE clause is required when generating an object file",
	"INVROUT":     "Line !UL: A ROUTINE clause is valid only when generating an object file",
	"OPENIN":      "error opening !AS as input",

	// The probe's round 2.
	"SYMTOOLONG":  "The symbol !AS is longer than 31 characters",
	"CONFROUTIMG": "Only one routine or image clause is allowed",
	"PATHUNRES":   "Line !UL: Path !AS cannot be resolved",
}
