package vmsdef

// Message is one VMS message's definition, from the system message file
// (VMS 7.3's, merged into Messages by internal/vmsdef/gen): what $GETMSG and
// $PUTMSG show for a condition value.
//
// A message is written "%FACILITY-S-IDENT, text": for SS$_ACCVIO that's
// "%SYSTEM-F-ACCVIO, access violation, reason mask=!XB, ...". The
// severity letter S isn't part of the definition: it comes from the
// condition value being shown.
type Message struct {
	// Facility is the name of the facility that defines the message
	// (SYSTEM, RMS, ...), and Ident its short identifier (ACCVIO).
	Facility string
	Ident    string

	// Text is the message text, a $FAO control string: "!XB" and the
	// like are replaced by values that describe one occurrence.
	Text string

	// FAOCount is how many $FAO parameters Text consumes.
	FAOCount int
}

// messageKeyMask selects the bits of a condition value that name a
// message: its facility (bits 16-27) and message number (bits 3-15). The
// severity (bits 0-2) and control bits (28-31) don't, so SS$_ACCVIO (12)
// and the same code with another severity find the same message.
const messageKeyMask = 0x0FFFFFF8

// LookupMessage returns the message for condition value code, if the
// system message file (or govax's own, govaxMessages) has one. The system facility's message 0 is
// SS$_NORMAL's, a success only: VMS 7.3 showed the other severities of
// it (0, 2, and 4) as having no message (testdata/dcl50's EXIT cases).
func LookupMessage(code uint32) (Message, bool) {
	if code&messageKeyMask == 0 && code&7 != 1 {
		return Message{}, false
	}

	m, ok := vaxMessages[code&messageKeyMask]
	if !ok {
		m, ok = Messages[code&messageKeyMask]
	}

	if !ok {
		m, ok = observedMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = forMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = strMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = backupMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = lbrMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = jbcMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = mountMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = dismountMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = cvtMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = pliMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = analdiskMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = utilityMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = govaxMessages[code&messageKeyMask]
	}

	if !ok {
		m, ok = hfsMessages[code&messageKeyMask]
	}

	if !ok && code&facilitySpecific == 0 {
		m, ok = sharedMessage(code)
	}

	return m, ok
}

// SystemMessage is LookupMessage for the messages VMS's system message
// file has, the ones $GETMSG and F$MESSAGE find: not those a utility
// keeps in its own image, as BACKUP does its own (backupMessages).
func SystemMessage(code uint32) (Message, bool) {
	if code>>16&0xFFF == BackupFacility && code&facilitySpecific != 0 {
		return Message{}, false
	}

	return LookupMessage(code)
}

// facilitySpecific is STS$V_FAC_SP (bit 15 of a condition value): set,
// the message number is the facility's own; clear, it is one of the
// shared messages (SHR$), which any facility may use, shown with that
// facility's name: LIB$_NOWILD (%X15112A) is SHR$_NOWILD (%X1128) as
// %LIB-E-NOWILD.
const facilitySpecific = 0x8000

// sharedMessages are the shared (SHR$) messages, by message number (bits
// 3-14, the severity cleared): all 116 of VMS 7.1's, numbers ^X200 to
// ^X273, as its $GETMSG showed them (testdata/pli135's P3; the numbers
// after ^X273 have none). The system message file govax's tables were made
// from doesn't have them. Some identifications name more than one message
// (BADVALUE, CONCAT, ...); each is its own number.
var sharedMessages = map[uint32]Message{
	0x1000: {Ident: "APPENDED", Text: "!AS appended to !AS (!UL block!%S)", FAOCount: 3},
	0x1008: {Ident: "APPENDED", Text: "!AS appended to !AS (!UL record!%S)", FAOCount: 3},
	0x1010: {Ident: "BADDATA", Text: "invalid data (!XB) at !XL", FAOCount: 2},
	0x1018: {Ident: "BADFIELD", Text: "!AS field invalid at !XL", FAOCount: 2},
	0x1020: {Ident: "BADDATA", Text: "invalid data (!XL) at !XL", FAOCount: 2},
	0x1028: {Ident: "BADDATA", Text: "invalid data (!XW) at !XL", FAOCount: 2},
	0x1030: {Ident: "BEGIN", Text: "!AS beginning", FAOCount: 1},
	0x1038: {Ident: "BEGIN", Text: "!AS beginning at !%D", FAOCount: 2},
	0x1040: {Ident: "BEGIN", Text: "!AS beginning at !%T", FAOCount: 2},
	0x1048: {Ident: "CLICB", Text: "CLI control block at !XL", FAOCount: 1},
	0x1050: {Ident: "CLOSEIN", Text: "error closing !AS as input", FAOCount: 1},
	0x1058: {Ident: "CLOSEOUT", Text: "error closing !AS as output", FAOCount: 1},
	0x1060: {Ident: "COPIED", Text: "!AS copied to !AS (!UL block!%S)", FAOCount: 3},
	0x1068: {Ident: "COPIED", Text: "!AS copied to !AS (!UL record!%S)", FAOCount: 3},
	0x1070: {Ident: "CREATED", Text: "!AS created", FAOCount: 1},
	0x1078: {Ident: "ENDED", Text: "!AS ended", FAOCount: 1},
	0x1080: {Ident: "ENDED", Text: "!AS ended at !%D", FAOCount: 2},
	0x1088: {Ident: "ENDED", Text: "!AS ended at !%T", FAOCount: 2},
	0x1090: {Ident: "NEWFILES", Text: "!UL file!%S created", FAOCount: 1},
	0x1098: {Ident: "OPENIN", Text: "error opening !AS as input", FAOCount: 1},
	0x10A0: {Ident: "OPENOUT", Text: "error opening !AS as output", FAOCount: 1},
	0x10A8: {Ident: "OVERLAY", Text: "!AS being overwritten", FAOCount: 1},
	0x10B0: {Ident: "READERR", Text: "error reading !AS", FAOCount: 1},
	0x10B8: {Ident: "REPLACED", Text: "!AS being replaced", FAOCount: 1},
	0x10C0: {Ident: "CONCAT", Text: "wildcard specification cannot be concatenated"},
	0x10C8: {Ident: "WILDOUTVER", Text: "wildcard version required for output file"},
	0x10D0: {Ident: "WRITEERR", Text: "error writing !AS", FAOCount: 1},
	0x10D8: {Ident: "ABORT", Text: "!AS aborted", FAOCount: 1},
	0x10E0: {Ident: "ABORT", Text: "!AS aborted at !%D", FAOCount: 2},
	0x10E8: {Ident: "ABORT", Text: "!AS aborted at !%T", FAOCount: 2},
	0x10F0: {Ident: "SYSERROR", Text: "!AS system service error at PC !XL", FAOCount: 2},
	0x10F8: {Ident: "SYNTAX", Text: "error parsing '!AS'", FAOCount: 1},
	0x1100: {Ident: "NOVALUE", Text: "'!AS' keyword requires a value", FAOCount: 1},
	0x1108: {Ident: "BADKEY", Text: "'!AS' is an invalid keyword", FAOCount: 1},
	0x1110: {Ident: "BADVALUE", Text: "'!AS' is an invalid keyword value", FAOCount: 1},
	0x1118: {Ident: "BADDELIM", Text: "invalid delimiter following '!AS'", FAOCount: 1},
	0x1120: {Ident: "BADLOGIC", Text: "internal logic error detected"},
	0x1128: {Ident: "NOWILD", Text: "no wildcard permitted"},
	0x1130: {Ident: "TEXT", Text: "!AS", FAOCount: 1},
	0x1138: {Ident: "CONCAT", Text: "indexed file cannot be concatenated"},
	0x1140: {Ident: "CONCAT", Text: "relative file cannot be concatenated"},
	0x1148: {Ident: "HIGHVER", Text: "higher version of !AS already exists", FAOCount: 1},
	0x1150: {Ident: "BADLOGIC", Text: "internal logic error detected at PC !XL", FAOCount: 1},
	0x1158: {Ident: "ATPC", Text: "at PC !XL", FAOCount: 1},
	0x1160: {Ident: "BADVALUE", Text: "'!AS' is an invalid number of copies", FAOCount: 1},
	0x1168: {Ident: "BADVALUE", Text: "'!AS' is an invalid form type", FAOCount: 1},
	0x1170: {Ident: "BADVALUE", Text: "'!AS' is an invalid job identifier", FAOCount: 1},
	0x1178: {Ident: "BADVALUE", Text: "'!AS' is an invalid job name", FAOCount: 1},
	0x1180: {Ident: "BADVALUE", Text: "'!AS' is an invalid priority", FAOCount: 1},
	0x1188: {Ident: "BADVALUE", Text: "'!AS' is an invalid queue name", FAOCount: 1},
	0x1190: {Ident: "BADVALUE", Text: "'!AS' is an invalid time specification", FAOCount: 1},
	0x1198: {Ident: "NOQUEUE", Text: "!AS queue does not exist", FAOCount: 1},
	0x11A0: {Ident: "NOJOB", Text: "job !UW not found in !AS queue", FAOCount: 2},
	0x11A8: {Ident: "NOJOB", Text: "job !AS not found in !AS queue", FAOCount: 2},
	0x11B0: {Ident: "SYSERROR", Text: "system service error"},
	0x11B8: {Ident: "NOTCOPIED", Text: "!AS not copied", FAOCount: 1},
	0x11C0: {Ident: "NOTCMPLT", Text: "!AS not completely copied", FAOCount: 1},
	0x11C8: {Ident: "RMSERROR", Text: "RMS service error"},
	0x11D0: {Ident: "UNXPCTSTS", Text: "unexpected status detected. Expected '!AS'. Found:", FAOCount: 1},
	0x11D8: {Ident: "CONCAT", Text: "hashed file cannot be concatenated"},
	0x11E0: {Ident: "INCOMPAT", Text: "!AS (input) and !AS (output) have incompatible attributes", FAOCount: 2},
	0x11E8: {Ident: "VALERR", Text: "specified value is out of legal range"},
	0x11F0: {Ident: "FILNOTDEL", Text: "error deleting !AS", FAOCount: 1},
	0x11F8: {Ident: "CONFDEL", Text: "!/!AS, delete? (Y or N): ", FAOCount: 1},
	0x1200: {Ident: "DELETED", Text: "!AS deleted", FAOCount: 1},
	0x1208: {Ident: "DELVER", Text: "explicit version number or wild card required"},
	0x1210: {Ident: "PURGEVER", Text: "version numbers not permitted"},
	0x1218: {Ident: "CLOSEDEL", Text: "error closing !AS", FAOCount: 1},
	0x1220: {Ident: "DIRTOOBUS", Text: "obsolete"},
	0x1228: {Ident: "NOFILPURG", Text: "no files purged"},
	0x1230: {Ident: "FILNOTPUR", Text: "error deleting !AS", FAOCount: 1},
	0x1238: {Ident: "SEARCHFAIL", Text: "error searching for !AS", FAOCount: 1},
	0x1240: {Ident: "DELINTERR", Text: "obsolete"},
	0x1248: {Ident: "PARSEFAIL", Text: "error parsing !AS", FAOCount: 1},
	0x1250: {Ident: "FILPURGED", Text: "!AS deleted", FAOCount: 1},
	0x1258: {Ident: "ENDABORT", Text: "!AS compilation aborted", FAOCount: 1},
	0x1260: {Ident: "ENDDIAGS", Text: "!AS completed with !UL diagnostic!%S", FAOCount: 2},
	0x1268: {Ident: "ENDNOOBJ", Text: "!AS completed with !UL diagnostic!%S - object deleted", FAOCount: 2},
	0x1270: {Ident: "HALTED", Text: "transfer has been halted"},
	0x1278: {Ident: "NOCMDMEM", Text: "no command memory has been allocated"},
	0x1280: {Ident: "QEMPTY", Text: "queue empty"},
	0x1288: {Ident: "CBT", Text: "insufficient contiguous space, file copied non-contiguously"},
	0x1290: {Ident: "EXISTS", Text: "!AS already exists", FAOCount: 1},
	0x1298: {Ident: "UNLOCKED", Text: "!AS unlocked", FAOCount: 1},
	0x12A0: {Ident: "RENAMED", Text: "!AS renamed to !AS", FAOCount: 2},
	0x12A8: {Ident: "PROTECTED", Text: "protection on !AS changed to !AS", FAOCount: 2},
	0x12B0: {Ident: "NOTLOCKED", Text: "!AS was not locked", FAOCount: 1},
	0x12B8: {Ident: "ACTIMAGE", Text: "error activating image !AS", FAOCount: 1},
	0x12C0: {Ident: "DIRNOTCRE", Text: "!AS directory file not created", FAOCount: 1},
	0x12C8: {Ident: "NODESTQUE", Text: "no such destination queue !AS", FAOCount: 1},
	0x12D0: {Ident: "ILLDESQUE", Text: "illegal destination queue name !AS", FAOCount: 1},
	0x12D8: {Ident: "NOTTERM", Text: "input device is not a terminal"},
	0x12E0: {Ident: "CONFQUAL", Text: "conflicting qualifiers"},
	0x12E8: {Ident: "ILLDIRCOPY", Text: "illegal directory copy of !AS attempted", FAOCount: 1},
	0x12F0: {Ident: "INSVIRMEM", Text: "insufficient virtual memory"},
	0x12F8: {Ident: "CREATEDSTM", Text: "!AS has been created in stream format", FAOCount: 1},
	0x1300: {Ident: "NOTRUNC", Text: "truncation not allowed for this file organization"},
	0x1308: {Ident: "PRODNOTINS", Text: "optional software product !AS not installed", FAOCount: 1},
	0x1310: {Ident: "TOTAL", Text: "!UL file!%S deleted (!UL block!%S)", FAOCount: 2},
	0x1318: {Ident: "FILPURG", Text: "!AS deleted (!UL block!%S)", FAOCount: 2},
	0x1320: {Ident: "FILDEL", Text: "!AS deleted (!UL block!%S)", FAOCount: 2},
	0x1328: {Ident: "INVQUAVAL", Text: "value '!AS' invalid for /!AS qualifier", FAOCount: 2},
	0x1330: {Ident: "NOFILES", Text: "no files selected"},
	0x1338: {Ident: "FILNOTACC", Text: "file not accessible !AS", FAOCount: 1},
	0x1340: {Ident: "QUALMISS", Text: "qualifier, !AS, missing from command line", FAOCount: 1},
	0x1348: {Ident: "FILSPCSRCH", Text: "file specification !AS contains a search list", FAOCount: 1},
	0x1350: {Ident: "NOSRCHLST", Text: "this command does not support search lists"},
	0x1358: {Ident: "NOSUCHID", Text: "unknown rights identifier"},
	0x1360: {Ident: "AMBIGANS", Text: "!AS is an ambiguous answer - supply more characters", FAOCount: 1},
	0x1368: {Ident: "INVALANS", Text: "!AS is an invalid answer", FAOCount: 1},
	0x1370: {Ident: "PRDCONT", Text: "Product execution continuing"},
	0x1378: {Ident: "NOTDELETED", Text: "error deleting !AS", FAOCount: 1},
	0x1380: {Ident: "NOMEANING", Text: "qualifiers !AS are no longer meaningful for the !AS command", FAOCount: 2},
	0x1388: {Ident: "OPENERR", Text: "error opening !AS", FAOCount: 1},
	0x1390: {Ident: "CLOSEERR", Text: "error closing !AS", FAOCount: 1},
	0x1398: {Ident: "BADFORMAT", Text: "format version mismatch in file !AS", FAOCount: 1},
}

// sharedMessage returns the shared message code names, with the
// facility's name the code's (SYSTEM for facility 0). A number the shared
// messages don't have is the system message of that number: VMS 7.1's
// $GETMSG gave JBC$_NOOPER (%X42892) as %JBC-E-NOOPER, SS$_NOOPER's
// text, and every message number from 0 to 1,023 of the JBC facility as
// the system message with JBC's name, whatever the severity
// (testdata/bat98/vax/bat98b.log's JBC MESSAGES).
func sharedMessage(code uint32) (Message, bool) {
	fac := code >> 16 & 0xFFF

	name, ok := MessageFacilities[fac]
	if !ok {
		name, ok = otherFacilities[fac]
	}

	if !ok {
		return Message{}, false
	}

	m, ok := sharedMessages[code&0x7FF8]
	if !ok && fac != 0 {
		if m, ok = vaxMessages[code&0x7FF8]; !ok {
			m, ok = Messages[code&0x7FF8]
		}
	}

	if !ok {
		return Message{}, false
	}

	m.Facility = name

	return m, true
}

// otherFacilities are facilities' names the system message file govax's
// tables were made from doesn't give (MessageFacilities), for the
// messages they share. PLI's own messages are pliMessages.
// The DCL utilities' are the facility numbers govax's commands put in
// their statuses, from the probes' $STATUS values: VMS 7.1's F$MESSAGE
// named each (testdata/msg157's round 2, "%LINK-F-OPENIN, error opening
// !AS as input" for %X1064109C, "%DUMP-E-NOMSG, Message number
// 10CD810A" for a message of DUMP's own).
var otherFacilities = map[uint32]string{
	JBCFacility:      "JBC",
	PLIFacility:      "PLI",
	HFSFacility:      "HFS",
	DIFFFacility:     "DIFF",
	CDUFacility:      "CDU",
	FORTFacility:     "FORT",
	PLIGFacility:     "PLIG",
	100:              "LINK",
	103:              "COPY",
	MountFacility:    "MOUNT",  // testdata/vol148: %MOUNT-F-DEVALLOC, %X10720844
	DismountFacility: "DISM",   // testdata/mnt193b's M01
	113:              "APPEND", // testdata/sel139's round 2, C.5
	119:              "SET",
	120:              "SHOW",
	121:              "DIRECT",
	133:              "EDT", // testdata/edt171b's C17: %EDT-F-NOMSG, %X008580A4
	134:              "LIBRAR",
	144:              "RENAME",
	146:              "DIRECT",
	147:              "DELETE",
	149:              "TYPE",
	163:              "BACKUP",
	177:              "ANALYZE",
	178:              "CONV",
	180:              "FDL",
	191:              "PRINT",
	RunFacility:      "RUN",
	193:              "SUBMIT",
	205:              "DUMP",
	215:              "SEARCH",
	251:              "QUEMAN",
	PSMFacility:      "PSM",
	CFacility:        "C",
}

// CFacility is the C run-time library's facility number. Its C$_EXITn
// conditions, the statuses DEC C's POSIX exit ends an image with, have
// no messages in VMS 7.1's message files, but F$MESSAGE named the
// facility: "%C-E-NOMSG, Message number 1035A00A" (testdata/exit175's
// P01).
const CFacility = 0x35

// PSMFacility is the print symbiont's facility number. VMS 7.1 has no
// definition macro for it ($PSMMSGDEF assembled as an unrecognized
// statement), but its condition showed it: a print job whose file was
// deleted before it printed ended with %X0106109A, %PSM-E-OPENIN, "error
// opening !AS as input" (testdata/prt161's third run, C03), facility 262
// with the shared OPENIN message.
const PSMFacility = 262

// PSMOpenIn is PSM-E-OPENIN, the condition a print job ends with when
// the symbiont can't open one of its files, the reason after it in the
// job's condition vector. SHOW ENTRY shows its text as VMS 7.1 did, with
// the !AS unfilled.
const PSMOpenIn = PSMFacility<<16 | 0x1098 | 2

// vaxMessages are messages VMS on a VAX words differently from the
// message file govax's tables were made from, whose text is in places the
// Alpha's (a 64-bit address shown with !XH, the PS rather than the PSL).
// LookupMessage finds them first. SS$_ACCVIO's is VMS 7.1's on a VAX
// (testdata/lib55, LIB$SYS_GETMSG), as every VAX log in testdata shows
// it. The others are the conditions of the hardware exceptions govax
// signals (corevms's exceptionCondition), whose PC and PSL a VAX shows
// as longwords after "PC=" and "PSL=": OPCDEC's, ROPRAND's, INTOVF's,
// and INTDIV's are as VMS 7.1 showed them (testdata/tb70), and TBIT's
// (testdata/trace73); the rest follow them, unconfirmed.
var vaxMessages = map[uint32]Message{
	0x00000008: {Facility: "SYSTEM", Ident: "ACCVIO", Text: "access violation, reason mask=!XB, virtual address=!XL, PC=!XL, PSL=!XL", FAOCount: 4},
	0x00000430: {Facility: "SYSTEM", Ident: "OPCCUS", Text: "opcode reserved to customer fault at PC=!XL, PSL=!XL", FAOCount: 2},
	0x00000438: {Facility: "SYSTEM", Ident: "OPCDEC", Text: "opcode reserved to Digital fault at PC=!XL, PSL=!XL", FAOCount: 2},
	0x00000448: {Facility: "SYSTEM", Ident: "RADRMOD", Text: "reserved addressing fault at PC=!XL, PSL=!XL", FAOCount: 2},
	0x00000450: {Facility: "SYSTEM", Ident: "ROPRAND", Text: "reserved operand fault at PC=!XL, PSL=!XL", FAOCount: 2},
	0x00000460: {Facility: "SYSTEM", Ident: "TBIT", Text: "T-bit pending trap at PC=!XL, PSL=!XL", FAOCount: 2},
	0x00000470: {Facility: "SYSTEM", Ident: "ARTRES", Text: "reserved arithmetic trap at PC=!XL, PSL=!XL", FAOCount: 2},
	0x00000478: {Facility: "SYSTEM", Ident: "INTOVF", Text: "arithmetic trap, integer overflow at PC=!XL, PSL=!XL", FAOCount: 2},
	0x00000480: {Facility: "SYSTEM", Ident: "INTDIV", Text: "arithmetic trap, integer divide by zero at PC=!XL, PSL=!XL", FAOCount: 2},
	0x00000488: {Facility: "SYSTEM", Ident: "FLTOVF", Text: "arithmetic trap, floating overflow at PC=!XL, PSL=!XL", FAOCount: 2},
	0x00000490: {Facility: "SYSTEM", Ident: "FLTDIV", Text: "arithmetic trap, floating/decimal divide by zero at PC=!XL, PSL=!XL", FAOCount: 2},
	0x00000498: {Facility: "SYSTEM", Ident: "FLTUND", Text: "arithmetic trap, floating underflow at PC=!XL, PSL=!XL", FAOCount: 2},
	0x000004A0: {Facility: "SYSTEM", Ident: "DECOVF", Text: "arithmetic trap, decimal overflow at PC=!XL, PSL=!XL", FAOCount: 2},
	0x000004A8: {Facility: "SYSTEM", Ident: "SUBRNG", Text: "arithmetic trap, subscript out of range at PC=!XL, PSL=!XL", FAOCount: 2},
	0x000004B0: {Facility: "SYSTEM", Ident: "FLTOVF_F", Text: "arithmetic fault, floating overflow at PC=!XL, PSL=!XL", FAOCount: 2},
	0x000004B8: {Facility: "SYSTEM", Ident: "FLTDIV_F", Text: "arithmetic fault, floating divide by zero at PC=!XL, PSL=!XL", FAOCount: 2},
	0x000004C0: {Facility: "SYSTEM", Ident: "FLTUND_F", Text: "arithmetic fault, floating underflow at PC=!XL, PSL=!XL", FAOCount: 2},
}

// observedMessages are messages the system message file govax's tables
// were made from doesn't have, as VMS 7.3 showed them (F$MESSAGE's
// text): CREATE's OPENOUT (testdata/dcl50's round 5). LookupMessage
// finds them after Messages.
var observedMessages = map[uint32]Message{
	0x009110A0: {Facility: "CREATE", Ident: "OPENOUT", Text: "error opening !AS as output", FAOCount: 1},

	// testdata/sel139's round 2 (docs/planning/PHASE-139 - file
	// selection qualifiers.md, C.5).
	RenameNoFiles & messageKeyMask: {Facility: "RENAME", Ident: "NOFILES", Text: "no files selected"},
	CLIQualMiss & messageKeyMask:   {Facility: "CLI", Ident: "QUALMISS", Text: "qualifier, !AS, missing from command line", FAOCount: 1},
	CLINoSuchID & messageKeyMask:   {Facility: "CLI", Ident: "NOSUCHID", Text: "unknown rights identifier"},

	// docs/planning/PHASE-158 - rounding out LIB.md, V.24 and V.35: the
	// condition DECnet-Plus's name service gave LIBRTL's node name
	// routines for a name it doesn't know, its text as $GETMSG gave it.
	IPCBckTrnsFail & messageKeyMask: {Facility: "IPC", Ident: "BCKTRNSFAIL", Text: "failure on the back translate address request"},

	// docs/planning/PHASE-161 - print queues.md, A.4: DEFINE/FORM of a
	// name that isn't one.
	QuemanInvForNam & messageKeyMask: {Facility: "QUEMAN", Ident: "INVFORNAM", Text: "'!AS' is an invalid form name", FAOCount: 1},

	// docs/planning/PHASE-174 - RUN process.md, A.7 and Decision 14: RUN
	// (Process)'s two failures.
	RunCreprc & messageKeyMask:    {Facility: "RUN", Ident: "CREPRC", Text: "process creation failed"},
	RunParseFail & messageKeyMask: {Facility: "RUN", Ident: "PARSEFAIL", Text: "error parsing !AS", FAOCount: 1},
}

// RunFacility is the facility of RUN (Process)'s messages, 192, as VMS
// 7.1 left RUN$_CREPRC in $STATUS (docs/planning/PHASE-174 - RUN
// process.md, A.7).
const RunFacility = 0xC0

// RunCreprc is RUN-F-CREPRC, "process creation failed", RUN (Process)'s
// failure when $CREPRC refuses, its status on the line after: VMS 7.1's
// $STATUS after it was %X10C0801C, RUN's own message 3, severe, with
// the message's bit, which a command adds (the phase doc's A.7).
// RunParseFail is RUN-F-PARSEFAIL, "error parsing !AS", an image that
// isn't there or a wildcard, refused before any process is made: VMS
// 7.1 showed its text but not its value, and govax gives it RUN's
// message 2 (unconfirmed).
const (
	RunCreprc    = RunFacility<<16 | 1<<15 | 3<<3 | 4
	RunParseFail = RunFacility<<16 | 1<<15 | 2<<3 | 4
)

// QuemanInvForNam is QUEMAN-F-INVFORNAM, DEFINE/FORM's refusal of a form
// name that isn't one, as VMS 7.1 left it in $STATUS (testdata/prt161's
// F14: "%QUEMAN-F-INVFORNAM, 'PRT161_FORM_NAME_OF_32_CHARACTERS' is an
// invalid form name", %X10FB801C): QUEMAN's own message 3, severe, the
// message's bit set.
const QuemanInvForNam = 0x10FB801C

// GovaxFacility is the facility number of govax's own conditions, those
// that describe govax rather than VMS. Facility numbers with bit 11 set
// (STS$V_CUST_DEF, bit 27 of a condition value) are the ones DIGITAL left
// for software other than its own; govax takes the last of them, which a
// program's own messages are least likely to use.
const GovaxFacility = 0xFFF

// GovaxNotImplemented is GOVAX-E-NOTIMPL, the condition a routine of a
// shareable image govax stands in for, but doesn't implement, signals
// after SS$_UNSUPPORTED (docs/planning/PHASE-53, Decision 6). Its one $FAO
// parameter is the routine's name, by descriptor. Facility-specific (bit
// 15), message 1, severity E.
const GovaxNotImplemented = GovaxFacility<<16 | 1<<15 | 1<<3 | 2

// GovaxNoGeneration and GovaxFreeNull are the causes PLIGRTL gives
// for PL/I's ERROR condition where VMS's PLI facility has no message for
// one (docs/planning/PHASE-127 - PLI conditions.md, A.12): a CONTROLLED
// variable used or freed with no generation, and FREE of a null pointer.
// Messages 2 and 3, severity I, as a secondary message after PLI$_ERROR,
// as PLI's causes are (PLIRTL_CONTROL.MAR has their values).
const (
	GovaxNoGeneration = GovaxFacility<<16 | 1<<15 | 2<<3 | 3
	GovaxFreeNull     = GovaxFacility<<16 | 1<<15 | 3<<3 | 3
)

// GovaxPrintFail is GOVAX-E-PRINTFAIL, the condition a print job ends
// with when the host's print command for one of its files can't start or
// exits with a nonzero status (docs/planning/PHASE-161 - print
// queues.md, Decision 10). It has no $FAO parameter: a job keeps its
// ending conditions without their arguments, as VMS's queue manager does,
// so SHOW QUEUE and SYNCHRONIZE show it as written. VMS has no host to
// print on, so no condition of its own fits.
//
// GovaxExitStatus, GovaxPrintJob, and GovaxHostFile are the lines that
// follow it in the OPCOM message the operator gets: the command's exit
// status (when it ran), the job (its name, queue, and entry), and the
// host file left in the queue directory, by its host path in double
// quotes. A last line, -GOVAX-I-REASON, is the command's first line of
// error output, if it wrote one.
//
// Messages 4 to 7, severities E, I, I, and I.
const (
	GovaxPrintFail  = GovaxFacility<<16 | 1<<15 | 4<<3 | 2
	GovaxPrintJob   = GovaxFacility<<16 | 1<<15 | 5<<3 | 3
	GovaxHostFile   = GovaxFacility<<16 | 1<<15 | 6<<3 | 3
	GovaxExitStatus = GovaxFacility<<16 | 1<<15 | 7<<3 | 3
)

// GovaxDetached is GOVAX-I-DETACHED, "!UL detached process!%S stopped":
// a single-user console's LOGOUT, which ends govax, says how many
// detached processes end with it (docs/planning/PHASE-174 - RUN
// process.md, Decision 15). On VMS they would outlive the logout.
// Message 8, informational.
const GovaxDetached = GovaxFacility<<16 | 1<<15 | 8<<3 | 3

// Messages VMS 7.1's utilities showed whose condition values aren't in
// VMS's definition files (testdata/sel139, docs/planning/PHASE-139 -
// file selection qualifiers.md's Parts B and C). Round 2 showed the
// values of RENAME's NOFILES and CLI's QUALMISS and NOSUCHID (C.5), as
// DCL left them in $STATUS, the message's bit set. INVQUAVAL and
// INVALANS are shared messages (SHR$_INVQUAVAL, SHR$_INVALANS) in CLI's
// facility, the form QUALMISS and NOSUCHID have, the facility number
// times 65536 plus the shared message's number; their severities are
// what VMS 7.1 showed (F, W). Their values weren't seen in $STATUS
// (unconfirmed), but the form is the one a program such as TYPE.EXE
// signals them with ($PUTMSG finds a shared message's text in any
// facility). INVQUAVAL, a command's failure, carries the message's bit
// as QUALMISS and NOSUCHID did (unconfirmed); INVALANS is only shown, a
// /CONFIRM answer that isn't one, never a status. CLI$_CONFQUAL is in
// the definitions (CLIConfQual).
const (
	RenameNoFiles = 0x00901333
	CLIQualMiss   = 0x10031344
	CLINoSuchID   = 0x1003135C
	CLIInvQuaVal  = 0x1003132C
	CLIInvalAns   = 0x00031368
)

// IPCBckTrnsFail is IPC-E-BCKTRNSFAIL, the condition VMS 7.1's node name
// routines returned for a name DECnet-Plus's name service didn't know
// (docs/planning/PHASE-158 - rounding out LIB.md, V.24 and V.35).
const IPCBckTrnsFail = 0x03B08492

// CLIConfQual is CLI$_CONFQUAL as VMS 7.1's DIRECTORY signaled it,
// severe: "%CLI-F-CONFQUAL, conflicting qualifiers"; with the message's
// bit, as $STATUS has it after the command shows it, as QUALMISS's did
// (unconfirmed: VMS's $STATUS after CONFQUAL wasn't seen).
const CLIConfQual = stsInhibitMsg | 0x38802&^7 | 4

// stsInhibitMsg is STS$M_INHIB_MSG, a condition value's "message shown"
// bit.
const stsInhibitMsg = 0x10000000

// govaxMessages are govax's own messages, in GovaxFacility. LookupMessage
// finds them after the system's.
var govaxMessages = map[uint32]Message{
	GovaxNotImplemented & messageKeyMask: {Facility: "GOVAX", Ident: "NOTIMPL", Text: "routine !AS is not implemented in govax", FAOCount: 1},
	GovaxNoGeneration & messageKeyMask:   {Facility: "GOVAX", Ident: "NOGENERATION", Text: "a CONTROLLED variable was used or freed with no generation allocated"},
	GovaxFreeNull & messageKeyMask:       {Facility: "GOVAX", Ident: "FREENULL", Text: "FREE was given a null pointer"},
	GovaxPrintFail & messageKeyMask:      {Facility: "GOVAX", Ident: "PRINTFAIL", Text: "host print command failed"},
	GovaxExitStatus & messageKeyMask:     {Facility: "GOVAX", Ident: "EXITSTATUS", Text: "the command's exit status was !UL", FAOCount: 1},
	GovaxPrintJob & messageKeyMask:       {Facility: "GOVAX", Ident: "PRINTJOB", Text: "job !AS (queue !AS, entry !UL) not printed", FAOCount: 3},
	GovaxHostFile & messageKeyMask:       {Facility: "GOVAX", Ident: "HOSTFILE", Text: "host file !AS kept", FAOCount: 1},
	GovaxDetached & messageKeyMask:       {Facility: "GOVAX", Ident: "DETACHED", Text: "!UL detached process!%S stopped", FAOCount: 1},
}

// FacilityName is facility fac's name as a message shows it: the system
// message file's (MessageFacilities), or one of govax's utilities'
// (otherFacilities), so a status of DIFFERENCES' with no message shows as
// "%DIFF-I-NOMSG, Message number 006C8013", as VMS 7.1 showed it.
func FacilityName(fac uint32) (string, bool) {
	if name, ok := MessageFacilities[fac]; ok {
		return name, true
	}

	name, ok := otherFacilities[fac]

	return name, ok
}
