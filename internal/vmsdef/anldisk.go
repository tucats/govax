package vmsdef

import "strings"

// ANALYZE/DISK_STRUCTURE's messages, facility ANALDISK (docs/planning/
// PHASE-163 - ANALYZE DISK_STRUCTURE.md, A.4). The texts are VMS's: as VMS
// 7.1 showed them where Phase 88's run did (testdata/vms88/vax/vms88.log:
// OPENQUOTA, FUTCREDAT, FUTREVDAT, ALLOCCLR, BADDIR, BAD_DIRSIZE,
// LOSTHEADER, FREESPADRIFT), and as the OpenVMS System Messages and Recovery
// Procedures Reference Manual gives them otherwise. A message about a file
// is two lines on VMS, the file, then the text after a tab ("!/!_").
//
// The facility number and the message numbers are govax's: VMS's never
// reached $STATUS in a run seen so far (ANALYZE/DISK_STRUCTURE ended with
// SS$_NORMAL whatever it found). So are the severities but those the log
// showed (W for the problems, I for OPENQUOTA and BAD_DIRSIZE):
// unconfirmed.

// AnaldiskFacility is ANALDISK's facility number (govax's).
const AnaldiskFacility = 0xFFB

// analdiskDefinition is one ANALDISK message: its identifier, severity
// letter, and $FAO text.
type analdiskDefinition struct {
	ident    string
	severity byte
	text     string
}

// fileText is the start of a message about a file: its FID, as
// "number,sequence,RVN", and its name; then the text on a second line.
const fileText = "file (!AS) !AS!/!_"

// analdiskDefinitions are the messages, in the order their codes are
// given (message number 1 up). Their order is permanent: a code is its
// place here.
var analdiskDefinitions = []analdiskDefinition{
	// The volume (stage 1), and starting.
	{"INVDEVICE", 'F', "invalid device !AS"},
	{"CHKPRIHOME", 'W', "invalid primary home block, VBN !UL, RVN !UL"},
	{"CHKALTHOME", 'W', "invalid alternate home block, VBN !UL, RVN !UL"},
	{"FINDHOME", 'F', "no valid home block, RVN !UL"},
	{"CHKSCB", 'W', "invalid storage control block, RVN !UL"},
	{"BADBITMAP", 'W', "BITMAP.SYS too small or not contiguous, RVN !UL"},
	{"PRIIHDBAD", 'W', "invalid primary index file header, RVN !UL"},
	{"ALTIHDBAD", 'W', "invalid alternate index file header, RVN !UL"},
	{"FINDIHD", 'F', "no valid index file header, RVN !UL"},
	{"OPENINDEX", 'F', "error opening INDEXF.SYS, RVN !UL"},
	{"OPENBITMAP", 'F', "error opening BITMAP.SYS, RVN !UL"},
	{"LOCKVOL", 'F', "error locking volume set - /REPAIR canceled"},
	{"NOREPAIR", 'F', "one or more volumes write locked - /REPAIR canceled"},

	// The quota file (stage 2).
	{"OPENQUOTA", 'I', "error opening QUOTA.SYS"},

	// The headers (stage 3).
	{"BADHEADER", 'W', fileText + "invalid file header"},
	{"BAD_MPOFFSET", 'I', "MPOFFSET field is bad"},
	{"AC_LSS_MP", 'I', "ACOFFSET field less than MPOFFSET"},
	{"RS_LSS_AC", 'I', "RSOFFSET field less than ACOFFSET"},
	{"FIDNUM_ZERO", 'I', "file number zero but not a valid deleted header"},
	{"HEADER_DEL", 'I', "deleted file header"},
	{"DELHEADER_BUSY", 'I', `deleted file header marked "busy" in index file bitmap`},
	{"INVHEADER_BUSY", 'I', `invalid file header marked "busy" in index file bitmap`},
	{"MAPAREA", 'W', fileText + "invalid map area"},
	{"FUTCREDAT", 'W', fileText + "creation date is in the future"},
	{"FUTREVDAT", 'W', fileText + "revision date is in the future"},
	{"FUTBAKDAT", 'W', fileText + "backup date is in the future"},
	{"DELHEADER", 'W', fileText + "marked for delete"},
	{"BBLHEADER", 'W', fileText + "contains suspected bad blocks"},
	{"LOCKHEADER", 'W', fileText + "deaccess locked"},
	{"BADEFBLK", 'W', fileText + "inconsistent EFBLK and map area"},
	{"BADHIBLK", 'W', fileText + "inconsistent HIBLK and map area"},
	{"INVEXTFID", 'W', fileText + "invalid extension file header forward link"},
	{"INVEXTHDR", 'W', fileText + "invalid extension file header sequence"},
	{"INVEXTBACK", 'W', fileText + "invalid extension file header back link"},
	{"WRONGOWNER", 'W', fileText + "inconsistent extension file header owner UIC"},
	{"MULTEXTHDR", 'W', fileText + "multiply allocated extension file header"},
	{"LOSTEXTHDR", 'W', fileText + "lost extension file header"},
	{"DIRNAME", 'W', "directory file !AS is not named '.DIR;1'"},
	{"READHEADER", 'E', fileText + "file header read error"},

	// The storage bitmap (stage 4).
	{"ALLOCCLR", 'W', "blocks incorrectly marked allocated!/!_LBN !UL to !UL, RVN !UL"},
	{"ALLOCSET", 'W', "blocks incorrectly marked free!/!_LBN !UL to !UL, RVN !UL"},
	{"ALLOCEXT", 'W', "blocks allocated to lost extension file header!/!_LBN !UL to !UL, RVN !UL"},
	{"MULTALLOC", 'W', fileText + "multiply allocated blocks VBN !UL to !UL LBN !UL to !UL, RVN !UL"},

	// The directories (stage 5).
	{"BADDIR", 'W', "directory !AS has invalid format"},
	{"BAD_DIRSIZE", 'I', "directory record has invalid size"},
	{"BADDIRENT", 'W', "invalid file identification in directory entry !AS"},
	{"BACKLINK", 'W', "incorrect directory back link !AS"},
	{"OPENDIR", 'E', "error opening directory !AS"},
	{"READDIR", 'E', "error reading directory !AS"},
	{"NOPRIVDIRSUM", 'W', "some directories protected against access cannot recover lost files"},

	// Lost files (stage 6), and the repairs' failures.
	{"LOSTHEADER", 'W', fileText + "not found in a directory"},
	{"LOSTSCAN", 'I', "due to directory errors, lost files will not be entered"},
	{"CREATELOST", 'E', "error creating directory [SYSLOST]"},
	{"ENTERLOST", 'E', fileText + "error entering file in directory [SYSLOST]"},
	{"REMOVE", 'E', "file (!AS) error removing directory entry"},
	{"DELETE", 'E', fileText + "error deleting file"},
	{"WRITEHEADER", 'E', fileText + "file header write error"},

	// Added after the table's first form (a code is its place, so new
	// messages go last).
	{"BADHIGHWATER", 'I', fileText + "inconsistent highwater mark and EFBLK"},
}

// analdiskCodes are the messages' condition values, by identifier.
var analdiskCodes = map[string]uint32{}

// analdiskMessages are ANALDISK's messages, keyed as Messages is.
var analdiskMessages = map[uint32]Message{}

func init() {
	for i, d := range analdiskDefinitions {
		sev := uint32(strings.IndexByte("WSEIF", d.severity))
		code := uint32(AnaldiskFacility)<<16 | 0x8000 | uint32(i+1)<<3 | sev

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
