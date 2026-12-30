package vmsdef

import (
	"fmt"
	"strconv"
	"strings"
)

// BACKUP's messages (docs/planning/PHASE-69 - backup save sets.md, subtask 6).
// The system message file govax's tables were made from doesn't have
// them, so they are as VMS V7.1's BACKUP V6.2 showed them in the probe's
// log (testdata/backup69/vax/backup69.log): the texts are its, written as
// $FAO control strings, and so are the condition values of the messages
// whose code $STATUS showed. BACKUP is facility 163 (%XA3): the probe's
// $STATUS of %X10A3800C is OPENIN, severity F, with STS$M_INHIB_MSG (bit
// 28) set because BACKUP had shown it.
//
// The success and informational messages never reached $STATUS (BACKUP
// ended with SS$_NORMAL after them), so their message numbers are
// govax's, counted down from the top of the facility's range, where
// BACKUP's own are least likely to be: unconfirmed. So are the messages
// govax's BACKUP adds for what VMS's would do and govax's doesn't, or
// what the probe didn't try (their texts govax's too).

// BackupFacility is BACKUP's facility number.
const BackupFacility = 0xA3

// backupCode is the condition value of BACKUP's message number n (bit 15,
// facility-specific, included in n) with severity sev.
func backupCode(n, sev uint32) uint32 {
	return BackupFacility<<16 | n<<3 | sev
}

// BACKUP's condition values, by message, each with the severity VMS
// showed it with (a caller may give OPENIN severity E, as a compare's
// missing file does).
var (
	// Codes the probe's $STATUS confirmed.
	BackupOpenIn     = backupCode(0x1001, 4)
	BackupOpenOut    = backupCode(0x1002, 2)
	BackupLisInpSav  = backupCode(0x1011, 4)
	BackupNotSaveSet = backupCode(0x1020, 4)
	BackupVBNMissing = backupCode(0x1045, 2)
	BackupVerifyErr  = backupCode(0x104E, 2)
	BackupNoFiles    = backupCode(0x1080, 0)

	// A save set on a device that doesn't exist (testdata/msg157's F13
	// and O17): %X10A38074.
	BackupParse = backupCode(0x100E, 4)

	// An image or incremental operation's specification that names more
	// than a device (testdata/inc202's I03 and R04): %X10A380C4 and
	// %X10A380CC.
	BackupImgFilSpe = backupCode(0x1018, 4)
	BackupIncFilSpe = backupCode(0x1019, 4)

	// VMS's texts, govax's codes.
	BackupCreated    = backupCode(0x1FFF, 1)
	BackupCreDir     = backupCode(0x1FFE, 1)
	BackupCopied     = backupCode(0x1FFD, 1)
	BackupCompared   = backupCode(0x1FFC, 1)
	BackupHeadCopied = backupCode(0x1FFB, 1)
	BackupNoBackup   = backupCode(0x1FFA, 3)
	BackupXorErrs    = backupCode(0x1FF9, 3)

	// govax's texts and codes.
	BackupBothSaveSets = backupCode(0x1FF8, 4)
	BackupCmpInpSav    = backupCode(0x1FF6, 4)

	// A save's (subtask 11; 0x1FF5 was NOTYET, for a save before it):
	// VMS's texts as the manual quotes them or as
	// VMS's BACKUP is known to word them, unconfirmed against the probe,
	// and govax's codes; the block and group sizes' texts are govax's.
	BackupSearchFail  = backupCode(0x1FF4, 2)
	BackupAccConflict = backupCode(0x1FF3, 0)
	// 0x1FF2 was BLOCKSIZE, govax's, before VMS's INVQUAVAL was known.
	BackupGroupSize = backupCode(0x1FF1, 4)

	// /RECORD's (docs/planning/PHASE-139 - file selection qualifiers.md,
	// subtask 9d): VMS 7.1's text (testdata/sel139), govax's code.
	BackupStartRecord = backupCode(0x1FF0, 3)

	// A file a save can't read (docs/planning/PHASE-151 - multiuser
	// close-out.md, subtask 9): VMS's shared READERR text, govax's code
	// and severity, unconfirmed.
	BackupReadErr = backupCode(0x1FEF, 2)

	// A save set in records of another length than its blocks
	// (docs/planning/PHASE-196 - save sets from elsewhere.md, Decision
	// 2): VMS 7.1's texts (testdata/bck196's B03, B12). Its $STATUS
	// after them was %X10A382CA, message 0x1059, severity E, given here
	// to INVRECSIZ, the last of them each time (unconfirmed: it may be
	// INVBLKSIZE's or INVRECTYP's); the other two codes are govax's.
	BackupInvRecSiz  = backupCode(0x1059, 2)
	BackupInvBlkSize = backupCode(0x1FEE, 2)
	BackupInvRecTyp  = backupCode(0x1FED, 2)

	// /VERIFY's second pass (Phase 196, Decision 3): VMS 7.1's text
	// (testdata/bck196's D04), govax's code.
	BackupStartVerify = backupCode(0x1FEC, 3)

	// The tape qualifiers on a disk save set (Phase 196, Decision 6):
	// VMS 7.1's texts (testdata/bck196's F07, F08). BADQUAL's code is
	// the one its $STATUS showed, %X10A380EC; BUFFQUAL left success, so
	// its code is govax's.
	BackupBadQual  = backupCode(0x101D, 4)
	BackupBuffQual = backupCode(0x1FEB, 3)

	// A save set on tape (docs/planning/PHASE-201 - BACKUP on tape.md):
	// VMS 7.1's texts (testdata/bck201). ABORT's and INCONQUALS's codes
	// are the ones their $STATUS showed, %X10A3819C and %X10A380E4; the
	// others are govax's, their severities VMS's. MOUNTERR's text ends
	// with a space, as VMS's did, and goes on in lines of its own: the
	// reason, then the question (BackupLabelMismatch and the rest).
	BackupAbort       = backupCode(0x1033, 4)
	BackupInconQuals  = backupCode(0x101C, 4)
	BackupMountErr    = backupCode(0x1FEA, 0)
	BackupLblOvrwrite = backupCode(0x1FE9, 3)

	// /ASSIST's (testdata/bck201's M04): VMS 7.1's texts, govax's codes.
	BackupOperAssist = backupCode(0x1FE8, 3)
	BackupOpReply    = backupCode(0x1FE7, 3)

	// A save set appended to a reel that isn't ANSI (W03, and the first
	// run's listing of a blank reel): VMS 7.1's texts; LABELERR's code
	// is its $STATUS's, %X10A3810C, NOTANSI's govax's.
	BackupLabelErr = backupCode(0x1021, 4)
	BackupNotANSI  = backupCode(0x1FE6, 4)

	// A qualifier's value BACKUP refuses (W06's /BLOCK_SIZE=2047 and
	// 65536): VMS 7.1's text and code, %X10A38064.
	BackupInvQuaVal = backupCode(0x100C, 4)

	// A save set across reels (M01 to M04): VMS 7.1's texts. DENSITY's
	// and NOT1STVOL's codes are their $STATUS's, %X10A38280 and
	// %X10A383F8; the others are govax's, their severities VMS's.
	BackupDensity    = backupCode(0x1050, 0)
	BackupNot1stVol  = backupCode(0x107F, 0)
	BackupResume     = backupCode(0x1FE5, 3)
	BackupReadyWrite = backupCode(0x1FE4, 3)
	BackupReadyRead  = backupCode(0x1FE3, 3)

	// /DELETE's pass after a save (docs/planning/PHASE-202 - image and
	// incremental backup.md, subtask 4): STARTDELETE is VMS 7.1's text
	// (testdata/inc202's D01), govax's code; DELETEERR, a file the pass
	// can't delete, is govax's text and code (unconfirmed).
	BackupStartDelete = backupCode(0x1FE2, 3)
	BackupDeleteErr   = backupCode(0x1FE1, 2)

	// /JOURNAL (subtask 6): JOURNAL, the journal a save writes, with
	// /LOG, is VMS 7.1's text (testdata/inc202's J01), govax's code;
	// WRITEERR, a journal the save can't write, govax's text and code
	// (unconfirmed).
	BackupJournal  = backupCode(0x1FE0, 3)
	BackupWriteErr = backupCode(0x1FDF, 2)

	// An image restore's and compare's output (subtask 9). MOUNTF11 is
	// VMS 7.1's text and code, its $STATUS %X10A380D4 for an image
	// compare with a disk mounted foreign (testdata/inc202's C01);
	// MOUNTFOR, an image restore's output mounted Files-11, is the
	// message beside it, its text and code unconfirmed. EXTINDEXF is VMS
	// 7.1's text (R03), govax's code; NOTIMGSET, a restore with /IMAGE
	// from a save set that isn't an image save's, govax's text and code.
	BackupMountF11  = backupCode(0x101A, 4)
	BackupMountFor  = backupCode(0x101B, 4)
	BackupExtIndexF = backupCode(0x1FDE, 3)
	BackupNotImgSet = backupCode(0x1FDD, 4)

	// An incremental restore's deletions (subtask 10): VMS 7.1's text and
	// severity (testdata/inc202's R02 and R03), govax's code.
	BackupIncDelete = backupCode(0x1FDC, 1)

	// /PHYSICAL's refusals (subtask 12): VMS 7.1's texts and codes, their
	// $STATUS %X10A380BC, %X10A38144, and %X10A3814C (testdata/inc202's
	// P01). PHYSAMEDEV, an input and output on one drive, and PHYSIZE,
	// an output of another size than the disk saved, are govax's texts
	// and codes: the manual refuses both, the probe didn't (unconfirmed).
	BackupPhyFilSpe  = backupCode(0x1017, 4)
	BackupPhySet     = backupCode(0x1028, 4)
	BackupNonPhySet  = backupCode(0x1029, 4)
	BackupPhySameDev = backupCode(0x1FDB, 4)
	BackupPhySize    = backupCode(0x1FDA, 4)
)

// MOUNTERR's reasons, each on the line after it, and its questions, on
// the line after the reason (testdata/bck201's W01 and W04).
const (
	BackupLabelMismatch = " its label does not match the one requested"
	BackupUnexpired     = " its expiration date is in the future"

	BackupAskOverwrite = " specify option (QUIT, NEW tape or OVERWRITE tape)"
	BackupAskNew       = " specify option (QUIT or NEW tape)"

	// BackupPrompt is the question's prompt.
	BackupPrompt = "BACKUP> "

	// BackupReadyPrompt is the prompt after READYWRITE and READYREAD,
	// for the next reel of a save set across reels (M01, M02).
	BackupReadyPrompt = `Enter "YES" when ready: `

	// BackupNonANSI is LBLOVRWRITE's name for the label of a reel that
	// has none: VMS 7.1 wrote five spaces after it, the name padded to
	// 12 characters and the message's own space.
	BackupNonANSI = "NON-ANSI    "
)

// backupMessages are BACKUP's messages, keyed as Messages is.
// LookupMessage finds them after the libraries' messages; SystemMessage doesn't, as
// VMS's system message file hasn't them (F$MESSAGE(%X10A3800C) was
// "%BACKUP-F-NOMSG, Message number 10A3800C": testdata/msg157, F13).
var backupMessages = map[uint32]Message{}

func init() {
	for code, m := range map[uint32]struct{ ident, text string }{
		BackupOpenIn:     {"OPENIN", "error opening !AS as input"},
		BackupOpenOut:    {"OPENOUT", "error opening !AS as output"},
		BackupLisInpSav:  {"LISINPSAV", "/LIST requires save set as input"},
		BackupNotSaveSet: {"NOTSAVESET", "!AS is not a BACKUP save set"},
		BackupVBNMissing: {"VBNMISSING", "!AS has missing blocks !UL through !UL"},
		BackupVerifyErr:  {"VERIFYERR", "verification error for block !UL of !AS"},
		BackupNoFiles:    {"NOFILES", "no files selected from !AS"},
		BackupParse:      {"PARSE", "error opening !AS"},
		BackupImgFilSpe:  {"IMGFILSPE", "/IMAGE specification must have only device name"},
		BackupPhyFilSpe:  {"PHYFILSPE", "/PHYSICAL specification must have only device name"},
		BackupPhySet:     {"PHYSET", "physical save set supplied to nonphysical operation"},
		BackupNonPhySet:  {"NONPHYSET", "nonphysical save set supplied to physical operation"},
		BackupPhySameDev: {"PHYSAMEDEV", "input and output are both !AS"},
		BackupPhySize:    {"PHYSIZE", "!AS has !UL blocks, not the !UL of the disk saved"},
		BackupIncFilSpe:  {"INCFILSPE", "/INCREMENTAL specification must have only device name"},
		BackupMountF11:   {"MOUNTF11", "!AS must be mounted Files-11"},
		BackupMountFor:   {"MOUNTFOR", "!AS must be mounted /FOREIGN"},
		BackupExtIndexF:  {"EXTINDEXF", "INDEXF.SYS on device !AS has been extended to accommodate restored files"},
		BackupNotImgSet:  {"NOTIMGSET", "!AS is not an image save set"},
		BackupIncDelete:  {"INCDELETE", "deleted !AS"},

		BackupCreated:    {"CREATED", "created !AS"},
		BackupCreDir:     {"CREDIR", "created directory !AS"},
		BackupCopied:     {"COPIED", "copied !AS"},
		BackupCompared:   {"COMPARED", "compared !AS"},
		BackupHeadCopied: {"HEADCOPIED", "copied !AS header"},
		BackupNoBackup:   {"NOBACKUP", "!AS data not copied, file marked NOBACKUP"},
		// "1 error": the plural is govax's guess.
		BackupXorErrs: {"XORERRS", "!UL error!%S recovered by redundancy group in !AS"},

		BackupBothSaveSets: {"BOTHSAVSET", "input and output cannot both be save sets"},
		BackupCmpInpSav:    {"CMPINPSAV", "/COMPARE requires save set as input"},

		BackupSearchFail:  {"SEARCHFAIL", "error searching for !AS"},
		BackupAccConflict: {"ACCONFLICT", "!AS is open for write by another user"},
		BackupGroupSize:   {"GROUPSIZE", "group size must be from 0 to 100"},
		BackupStartRecord: {"STARTRECORD", "starting backup date recording pass"},
		BackupReadErr:     {"READERR", "error reading !AS"},
		BackupInvRecSiz:   {"INVRECSIZ", "invalid record size in save set"},
		BackupInvBlkSize:  {"INVBLKSIZE", "invalid block size in save set"},
		BackupInvRecTyp:   {"INVRECTYP", "invalid record type in save set"},
		BackupStartVerify: {"STARTVERIFY", "starting verification pass"},
		BackupBadQual:     {"BADQUAL", "qualifier !AS is inconsistent with the operation type"},
		BackupBuffQual:    {"BUFFQUAL", "/BUFFER_COUNT qualifier obsolete - ignored"},
		BackupAbort:       {"ABORT", "operator requested abort on fatal error"},
		BackupMountErr:    {"MOUNTERR", "volume !UL on !AS was not mounted because "},
		BackupInconQuals:  {"INCONQUALS", "qualifier !AS contradicts qualifier !AS"},
		BackupLblOvrwrite: {"LBLOVRWRITE", "volume label !AS overwritten, new label is !AS "},
		BackupOperAssist:  {"OPERASSIST", "operator assistance has been requested"},
		BackupOpReply:     {"OPREPLY", "operator reply is \"!AS\""},
		BackupLabelErr:    {"LABELERR", "error in tape label processing on !AS"},
		BackupNotANSI:     {"NOTANSI", "tape is not valid ANSI format"},
		BackupInvQuaVal:   {"INVQUAVAL", "value '!AS' invalid for !AS qualifier"},
		BackupDensity:     {"DENSITY", "!AS does not support specified density - default used"},
		BackupNot1stVol:   {"NOT1STVOL", "!AS is not the start of a save set"},
		BackupResume:      {"RESUME", "resuming operation on volume !UL"},
		BackupReadyWrite:  {"READYWRITE", "mount volume !UL on !AS for writing"},
		BackupReadyRead:   {"READYREAD", "mount volume !UL on !AS for reading"},
		BackupStartDelete: {"STARTDELETE", "starting file deletion pass"},
		BackupDeleteErr:   {"DELETEERR", "error deleting !AS"},
		BackupJournal:     {"JOURNAL", "journaling to !AS"},
		BackupWriteErr:    {"WRITEERR", "error writing !AS"},
	} {
		backupMessages[code&messageKeyMask] = Message{
			Facility: "BACKUP", Ident: m.ident, Text: m.text, FAOCount: strings.Count(m.text, "!") - strings.Count(m.text, "!%S"),
		}
	}
}

// FormatMessage is the message for condition value code with its $FAO
// parameters args, without the leading "%", as $PUTMSG shows it:
// "BACKUP-S-CREATED, created DUA1:[R1.B69]ACL.TXT;1". It knows the
// directives BACKUP's and ANALDISK's messages use: !AS (a string), !UL
// (an unsigned number), !%S ("s" unless the last number was 1), !/ (a new
// line), and !_ (a tab). A code with no
// message is "NONAME-...-NOMSG", as $GETMSG gives it.
func FormatMessage(code uint32, args ...any) string {
	severity := "WSEIF???"[code&7 : code&7+1]

	m, ok := LookupMessage(code)
	if !ok {
		return fmt.Sprintf("NONAME-%s-NOMSG, Message number %08X", severity, code)
	}

	var (
		b    strings.Builder
		last uint64
	)

	text := m.Text
	for text != "" {
		i := strings.IndexByte(text, '!')
		if i < 0 {
			b.WriteString(text)

			break
		}

		b.WriteString(text[:i])
		text = text[i:]

		switch {
		case strings.HasPrefix(text, "!AS") && len(args) > 0:
			fmt.Fprint(&b, args[0])
			args, text = args[1:], text[3:]
		case strings.HasPrefix(text, "!UL") && len(args) > 0:
			last = unsigned(args[0])
			b.WriteString(strconv.FormatUint(last, 10))
			args, text = args[1:], text[3:]
		case strings.HasPrefix(text, "!/"):
			b.WriteByte('\n')
			text = text[2:]
		case strings.HasPrefix(text, "!_"):
			b.WriteByte('\t')
			text = text[2:]
		case strings.HasPrefix(text, "!%S"):
			if last != 1 {
				b.WriteString("s")
			}

			text = text[3:]
		default:
			b.WriteByte('!')
			text = text[1:]
		}
	}

	return m.Facility + "-" + severity + "-" + m.Ident + ", " + b.String()
}

// unsigned is a !UL parameter's value: any of Go's integers.
func unsigned(a any) uint64 {
	switch v := a.(type) {
	case int:
		return uint64(v)
	case int64:
		return uint64(v)
	case uint32:
		return uint64(v)
	case uint64:
		return v
	}

	return 0
}
