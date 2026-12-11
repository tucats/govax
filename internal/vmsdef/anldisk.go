package vmsdef

import "strings"

// ANALYZE/DISK_STRUCTURE's messages, facility ANALDISK (docs/planning/
// PHASE-163 - ANALYZE DISK_STRUCTURE.md, A.4). The texts are VMS's: as VMS
// 7.1 showed them where Phase 88's run did (testdata/vms88/vax/vms88.log:
// OPENQUOTA, FUTCREDAT, FUTREVDAT, ALLOCCLR, BADDIR, BAD_DIRSIZE,
// LOSTHEADER, FREESPADRIFT), and as the OpenVMS System Messages and Recovery
// Procedures Reference Manual gives them otherwise. A message about a file
// is two lines on VMS, the file, then the text after a tab ("!/!_").
// The Phase 163 probe's run (testdata/ana163/vax/ana163.raw) corrected
// several (LOSTEXTHDR, MULTALLOC, BADDIRENT, BACKLINK, the _BUSY reasons)
// and added the rest at the table's end.
//
// The facility number is VMS's, 165, and so are the message numbers of
// GETDVI (6), INVDEVICE (7), and OPENINDEX (10): VMS 7.1's $STATUS after
// each fatal error (the Phase 163 probe, V0A: %X10A58034, %X10A5803C,
// %X10A58054, STS$M_INHIB_MSG set). The other messages' numbers are
// govax's, from 100 up so as not to take one of VMS's: unconfirmed. So are
// the severities but those the logs showed (W for the problems, I for
// OPENQUOTA and BAD_DIRSIZE, F for the three above).

// AnaldiskFacility is ANALDISK's facility number.
const AnaldiskFacility = 165

// analdiskGovaxNumbers is where the message numbers govax gives begin.
const analdiskGovaxNumbers = 100

// analdiskDefinition is one ANALDISK message: its identifier, severity
// letter, and $FAO text.
type analdiskDefinition struct {
	ident    string
	severity byte
	text     string

	// number is VMS's message number, where a run has shown it; 0 for
	// one govax numbers.
	number uint32
}

// fileText is the start of a message about a file: its FID, as
// "number,sequence,RVN", and its name; then the text on a second line.
const fileText = "file (!AS) !AS!/!_"

// analdiskDefinitions are the messages. Those without VMS's number are
// numbered in this order, from analdiskGovaxNumbers up, so their order
// is permanent: new ones go at the end.
var analdiskDefinitions = []analdiskDefinition{
	// The volume (stage 1), and starting.
	{"INVDEVICE", 'F', "invalid device !AS", 7},
	{"CHKPRIHOME", 'W', "invalid primary home block, VBN !UL, RVN !UL", 0},
	{"CHKALTHOME", 'W', "invalid alternate home block, VBN !UL, RVN !UL", 0},
	{"FINDHOME", 'F', "no valid home block, RVN !UL", 0},
	{"CHKSCB", 'W', "invalid storage control block, RVN !UL", 0},
	{"BADBITMAP", 'W', "BITMAP.SYS too small or not contiguous, RVN !UL", 0},
	{"PRIIHDBAD", 'W', "invalid primary index file header, RVN !UL", 0},
	{"ALTIHDBAD", 'W', "invalid alternate index file header, RVN !UL", 0},
	{"FINDIHD", 'F', "no valid index file header, RVN !UL", 0},
	{"OPENINDEX", 'F', "error opening INDEXF.SYS, RVN !UL", 10},
	{"OPENBITMAP", 'F', "error opening BITMAP.SYS, RVN !UL", 0},
	// VMS 7.1's LOCKVOL (the Phase 163 probe, V0F): severity E, and
	// "cancelled" where the messages manual has "canceled"; NOREPAIR taken
	// to be its like (unconfirmed).
	{"LOCKVOL", 'E', "error locking volume set - /REPAIR cancelled", 0},
	{"NOREPAIR", 'E', "one or more volumes write locked - /REPAIR cancelled", 0},

	// The quota file (stage 2).
	{"OPENQUOTA", 'I', "error opening QUOTA.SYS", 0},

	// The headers (stage 3).
	{"BADHEADER", 'W', fileText + "invalid file header", 0},
	{"BAD_MPOFFSET", 'I', "MPOFFSET field is bad", 0},
	{"AC_LSS_MP", 'I', "ACOFFSET field less than MPOFFSET", 0},
	{"RS_LSS_AC", 'I', "RSOFFSET field less than ACOFFSET", 0},
	{"FIDNUM_ZERO", 'I', "file number zero but not a valid deleted header", 0},
	{"HEADER_DEL", 'I', "deleted file header", 0},
	{"DELHEADER_BUSY", 'I', `deleted file header marked "busy"!/!_in index file bitmap`, 0},
	{"INVHEADER_BUSY", 'I', `invalid file header marked "busy"!/!_in index file bitmap`, 0},
	{"MAPAREA", 'W', fileText + "invalid map area", 0},
	{"FUTCREDAT", 'W', fileText + "creation date is in the future", 0},
	{"FUTREVDAT", 'W', fileText + "revision date is in the future", 0},
	{"FUTBAKDAT", 'W', fileText + "backup date is in the future", 0},
	{"DELHEADER", 'W', fileText + "marked for delete", 0},
	{"BBLHEADER", 'W', fileText + "contains suspected bad blocks", 0},
	{"LOCKHEADER", 'W', fileText + "deaccess locked", 0},
	{"BADEFBLK", 'W', fileText + "inconsistent EFBLK and map area", 0},
	{"BADHIBLK", 'W', fileText + "inconsistent HIBLK and map area", 0},
	{"INVEXTFID", 'W', fileText + "invalid extension file header forward link", 0},
	{"INVEXTHDR", 'W', fileText + "invalid extension file header sequence", 0},
	{"INVEXTBACK", 'W', fileText + "invalid extension file header back link", 0},
	{"WRONGOWNER", 'W', fileText + "inconsistent extension file header owner UIC", 0},
	{"MULTEXTHDR", 'W', fileText + "multiply allocated extension file header", 0},
	{"LOSTEXTHDR", 'W', fileText + "claims to be an extension file header", 0},
	{"DIRNAME", 'W', "directory file !AS is not named '.DIR;1'", 0},
	{"READHEADER", 'W', fileText + "file header read error", 0},

	// The storage bitmap (stage 4).
	{"ALLOCCLR", 'W', "blocks incorrectly marked allocated!/!_LBN !UL to !UL, RVN !UL", 0},
	{"ALLOCSET", 'W', "blocks incorrectly marked free!/!_LBN !UL to !UL, RVN !UL", 0},
	{"ALLOCEXT", 'W', "blocks allocated to lost extension file header!/!_LBN !UL to !UL, RVN !UL", 0},
	{"MULTALLOC", 'W', fileText + "multiply allocated blocks!/!_VBN !UL to !UL!/!_LBN !UL to !UL, RVN !UL", 0},

	// The directories (stage 5).
	{"BADDIR", 'W', "directory !AS has invalid format", 0},
	{"BAD_DIRSIZE", 'I', "directory record has invalid size", 0},
	{"BADDIRENT", 'W', "invalid file identification in directory entry!/!_!AS", 0},
	{"BACKLINK", 'W', "directory (!AS) !AS!/!_incorrect back link for entry !AS", 0},
	{"OPENDIR", 'E', "error opening directory !AS", 0},
	{"READDIR", 'E', "error reading directory !AS", 0},
	{"NOPRIVDIRSUM", 'W', "some directories protected against access cannot recover lost files", 0},

	// Lost files (stage 6), and the repairs' failures.
	{"LOSTHEADER", 'W', fileText + "not found in a directory", 0},
	{"LOSTSCAN", 'I', "due to directory errors, lost files will not be entered", 0},
	{"CREATELOST", 'E', "error creating directory [SYSLOST]", 0},
	{"ENTERLOST", 'E', fileText + "error entering file in directory [SYSLOST]", 0},
	{"REMOVE", 'E', "file (!AS) error removing directory entry", 0},
	{"DELETE", 'E', fileText + "error deleting file", 0},
	{"WRITEHEADER", 'E', fileText + "file header write error", 0},

	// Added after the table's first form (a code is its place, so new
	// messages go last).
	{"BADHIGHWATER", 'I', fileText + "inconsistent highwater mark and EFBLK", 0},
	{"GETDVI", 'F', "error getting device characteristics, RVN !UL", 6},

	// From the Phase 163 probe's run (testdata/ana163/vax/ana163.raw), as
	// VMS 7.1 wrote them.
	{"BAD_CHECKSUM", 'I', "header checksum invalid", 0},
	{"IDLEHEADER_BUSY", 'I', `idle file header marked "busy"!/!_no user action necessary`, 0},
	{"BAD_DIRHEADER", 'I', "no valid file header for directory", 0},
	{"BAD_DIRFIDSEQ", 'I', "invalid file sequence number in directory file ID", 0},
	{"BADDIRATTR", 'W', "directory !AS has invalid attributes", 0},
	{"BAD_DIRCONTIG", 'I', "directory file not contiguous", 0},
	{"BAD_DIRNOSPAN", 'I', "NOSPAN bit not set in directory file header", 0},
	{"BAD_DIREFBLK", 'I', "EFBLK indicates zero length directory file", 0},
	{"FREESPADRIFT", 'W', "free block count of !UL is incorrect (RVN !UL);!/!_the correct value is !UL", 0},
	// The qualifiers' (Phase 163, subtask 7): STARTHMSCAN and ENDHMSCAN
	// as VMS 7.1 gave them (the probe, V0C); BAD_RECATTR as the utilities
	// manual's example lays it out (its severity I; the texts' tabs
	// unconfirmed); READCHECK govax's own, unconfirmed.
	{"STARTHMSCAN", 'I', "starting home block scan RVN !UL", 0},
	{"ENDHMSCAN", 'I', "home block scan completed RVN !UL", 0},
	{"BAD_RECATTR", 'I', fileText + "file record format: !AS!/!_inconsistent file attributes: !AS", 0},
	{"READCHECK", 'W', fileText + "read check error, VBN !UL, LBN !UL", 0},
	// Stage 7 (Phase 164): VMS 7.1's text and severity, two lines
	// (testdata/dq164, R7A); the owner as VMS showed one with no name,
	// in numbers.
	{"INCQUOTA", 'W', "QUOTA.SYS indicates !UL blocks used,!/!_actual use is !UL blocks for !AS", 0},
}

// analdiskCodes are the messages' condition values, by identifier.
var analdiskCodes = map[string]uint32{}

// analdiskMessages are ANALDISK's messages, keyed as Messages is.
var analdiskMessages = map[uint32]Message{}

func init() {
	next := uint32(analdiskGovaxNumbers)

	for _, d := range analdiskDefinitions {
		number := d.number
		if number == 0 {
			number = next
			next++
		}

		// Bit 15 marks a facility's own message (STS$V_FAC_SP); the
		// message number is above the three bits of severity.
		sev := uint32(strings.IndexByte("WSEIF", d.severity))
		code := uint32(AnaldiskFacility)<<16 | 0x8000 | number<<3 | sev

		analdiskCodes[d.ident] = code
		analdiskMessages[code&messageKeyMask] = Message{
			Facility: "ANALDISK", Ident: d.ident, Text: d.text,
			FAOCount: strings.Count(d.text, "!AS") + strings.Count(d.text, "!UL"),
		}
	}
}

// AnaldiskCode is the condition value of ANALDISK's message ident, with
// its severity, and whether there is such a message.
func AnaldiskCode(ident string) (uint32, bool) {
	code, ok := analdiskCodes[ident]

	return code, ok
}
