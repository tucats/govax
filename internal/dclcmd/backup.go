package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The BACKUP command (docs/planning/PHASE-69 - backup save sets.md, subtask 6):
// the command as its qualifiers' places give it, the operation its
// specifiers name, the input save set opened and read, and BACKUP's
// messages for what goes wrong on the way. The operations themselves are
// in their own files: listing (backuplist.go), restoring
// (backuprestore.go), comparing (backupcompare.go), and saving
// (backupsave.go).
//
// # Where a qualifier stands
//
// VMS's BACKUP reads a qualifier by its place on the command line (the
// System Management Utilities Reference Manual, 7.2): one after the verb
// is a command qualifier (/LIST, /LOG, /COMPARE), one after the input
// specifier an input save-set qualifier (/SELECT, /CRC) or an input
// file-selection qualifier (/SINCE, /EXCLUDE), and one after the output
// specifier an output save-set qualifier (/BLOCK_SIZE, /COMMENT) or an
// output file qualifier (/NEW_VERSION). The grammar gives each specifier
// its own qualifiers (console.dcl's BACKUP), so the console's binding
// hands this file a BackupCommand already sorted.

// BackupExisting is what a restore does with a file that's already there:
// the output file qualifiers /NEW_VERSION, /OVERLAY, and /REPLACE, of
// which a command may give one. With none, the file isn't restored
// (OPENOUT, "-RMS-E-FEX, file already exists, not superseded").
type BackupExisting int

const (
	BackupKeepExisting BackupExisting = iota
	BackupNewVersion
	BackupOverlay
	BackupReplace
)

// BackupCommand is one BACKUP command.
type BackupCommand struct {
	// Command is the command line, which a save records in its summary.
	Command string

	// Input is the input specifier, Inputs its list's elements (Input's
	// Text is the first); Output is the output specifier, nil when the
	// command has none (/LIST alone).
	Input  BackupSpecifier
	Inputs []string
	Output *BackupSpecifier

	// The command qualifiers. ListFile is /LIST's file, "" for
	// SYS$OUTPUT.
	List           bool
	ListFile       string
	Full, Brief    bool
	Log            bool
	Compare        bool
	IgnoreNoBackup bool

	// Record is /RECORD: a save sets each file it saved's backup date to
	// the time the save began (backupSave.record).
	Record bool

	// Image is /IMAGE: a save takes the whole volume its input names,
	// every file and the volume's parameters (backupimage.go).
	Image bool

	// Incremental is /INCREMENTAL: a restore lays an incremental save set
	// over the volume its output names (backupincrestore.go).
	Incremental bool

	// Physical is /PHYSICAL: the operation takes a disk's logical
	// blocks, without regard to its files (backupphysical.go); physical
	// is a save's or a copy's input disk, opened when the command
	// begins.
	Physical bool
	physical *physicalInput

	// Truncate is /TRUNCATE: a restore or a copy gives a sequential file
	// the blocks its data uses, not the saved allocation. Volume is
	// /VOLUME, a disk volume set's volume: refused (backupVolume).
	Truncate bool
	Volume   bool

	// NoInitialize is /NOINITIALIZE: an image restore initializes its
	// output from the output's own home block rather than the save
	// set's volume summary (backupimagerestore.go).
	NoInitialize bool

	// image is what an image save keeps of its input volume, read when
	// the command begins (imageInput).
	image *rms.ImageVolume

	// Verify is /VERIFY: a save or a restore compares what it wrote once
	// it has written it (backupverify.go).
	Verify bool

	// Confirm is /CONFIRM: a save asks about each file before it takes
	// it; Delete is /DELETE: a save deletes the files it saved once the
	// save set is written (backupdelete.go).
	Confirm, Delete bool

	// Journal is /JOURNAL, JournalFile its file ("" for BACKUP.BJL): a
	// save records itself in the journal, and /LIST with no input lists
	// the journal (backupjournal.go).
	Journal     bool
	JournalFile string

	// Interchange is /INTERCHANGE: a save writes no file's ACL, and a
	// restore sets none; the directories a restore creates take the
	// process's default protection, less delete, not the save set's
	// (backupRestore.restore, rms.RestoreOptions.Interchange).
	Interchange bool

	// ReleaseTape is /RELEASE_TAPE, a save to tape's (the tape dismounted
	// and unloaded after it), which anything else refuses (BADQUAL);
	// BufferCount is /BUFFER_COUNT, obsolete and ignored (BUFFQUAL).
	ReleaseTape, BufferCount bool

	// The output's tape qualifiers (backuptape.go): TapeExpiration is
	// /TAPE_EXPIRATION's date, the save set's expiration, and Density
	// /DENSITY's value, each "" when not given. A disk save set ignores
	// them (docs/planning/PHASE-196 - save sets from elsewhere.md,
	// Decision 6).
	TapeExpiration, Density string

	IgnoreInterlock bool

	// The tape's label processing (backuptape.go): IgnoreLabel is
	// /IGNORE=LABEL_PROCESSING, the reel's label and expiration not
	// checked; ExactOrder is the output's /EXACT_ORDER, the labels taken
	// in the order /LABEL gives them, the reel's own when it gives none;
	// NoAssist is /NOASSIST, BACKUP's questions asked at the terminal
	// rather than of the operators.
	IgnoreLabel, ExactOrder, NoAssist bool

	// The input save-set qualifiers: /CRC (check each block's CRC) and
	// /SELECT. /EXCLUDE is both an input save-set qualifier (with
	// /SELECT, on a restore or compare) and an input file-selection
	// qualifier (on a save), and is Selection's.
	CheckCRC bool
	Select   []string

	// Selection is the input file-selection qualifiers: /EXCLUDE,
	// /SINCE and /BEFORE, the date they test (BACKUP's default
	// /MODIFIED, the manual's /SINCE), and /BY_OWNER.
	Selection SelectionQualifiers

	// The output save-set qualifiers: /CRC, /BLOCK_SIZE and /GROUP_SIZE
	// (nil when not given), /COMMENT, and /BY_OWNER, which as an output
	// file qualifier is a restore's owner option (DEFAULT, ORIGINAL,
	// PARENT, or a UIC; "" for ORIGINAL).
	WriteCRC    bool
	BlockSize   *int
	GroupSize   *int
	Comment     string
	OutputOwner *string

	// Protection is the output save set's /PROTECTION, its categories as
	// the grammar gave them ("S:RWED", "W:R"; nil without it), merged
	// into the protection a save set file on a volume would otherwise get
	// (the previous version's, the directory's default protection ACE, or
	// the process default), as the DCL Dictionary describes it. A
	// restore's files keep their saved protection; /PROTECTION is only a
	// save's (unconfirmed: the probe didn't ask).
	Protection []string

	// Existing is the output file qualifiers' choice.
	Existing BackupExisting
}

// Backup runs a BACKUP command.
func (c *Context) Backup(cmd BackupCommand) error {
	err := c.backup(cmd)

	// A wait for a reel or an operator that a Ctrl/Y ended leaves
	// $STATUS as it was, as MOUNT's does (unconfirmed for BACKUP).
	if errors.Is(err, errMountCanceled) {
		if c.KeepStatus != nil {
			c.KeepStatus()
		}

		return nil
	}

	return err
}

// backup is Backup's command, carried out.
func (c *Context) backup(cmd BackupCommand) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	// BACKUP/LIST/JOURNAL with no input lists the journal; with an
	// input it lists the save set, the journal ignored, as VMS 7.1's did
	// (testdata/inc202's J01 and E01).
	if cmd.List && cmd.Journal && cmd.Input.Text == "" {
		return c.listJournal(cmd)
	}

	if cmd.Output == nil && !cmd.List {
		// VMS's DCL asks for "_To:" at a terminal, as govax's would for a
		// parameter with a prompt; from a procedure it's INSFPRM.
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	// An input or an output on a tape drive is a save set, /SAVE_SET or
	// not (backuptape.go). BACKUP moves the tape through rms, not the
	// driver, so the drive's record (DEVDEPEND, DEVSTS) is brought up to
	// date when it is done, as MOUNT's is, for SHOW DEVICE and $GETDVI.
	if t, onTape := c.tapeSpecifier(cmd.Input); onTape {
		cmd.Input.SaveSet = true

		defer c.updateTapeDevice(t.physical)
	}

	if cmd.Output != nil {
		if t, onTape := c.tapeSpecifier(*cmd.Output); onTape {
			out := *cmd.Output
			out.SaveSet = true
			cmd.Output = &out

			defer c.updateTapeDevice(t.physical)
		}
	}

	if err := c.backupVolume(cmd); err != nil {
		return err
	}

	// /PHYSICAL's operations (backupphysical.go).
	if handled, err := c.physicalCommand(&cmd); handled {
		return err
	}

	// /INCREMENTAL's specifiers (backupincrestore.go).
	if err := incrementalCommand(cmd); err != nil {
		return err
	}

	// /IMAGE's specifiers, and an image save's volume (backupimage.go).
	if err := c.imageCommand(&cmd); err != nil {
		return err
	}

	op, err := BackupOperationFor(cmd.Input, cmd.Output, cmd.List, cmd.Compare)
	if err != nil {
		return backupOperationFailure(err)
	}

	if _, err := qualifierProtection(cmd.Protection, backupSyntax); err != nil {
		return err
	}

	if err := c.tapeQualifiers(cmd, op); err != nil {
		return err
	}

	switch op {
	case BackupList:
		return c.listSaveSet(cmd)
	case BackupRestore:
		return c.restoreSaveSet(cmd)
	case BackupCompare:
		return c.compareSaveSet(cmd)
	case BackupCopy:
		return c.backupCopy(cmd)
	case BackupCompareFiles:
		return c.backupCompareFiles(cmd)
	}

	return c.saveSaveSet(cmd)
}

// tapeQualifiers reports the tape qualifiers op doesn't take, as VMS
// 7.1 did (testdata/bck196's F07, F08): /RELEASE_TAPE, but on a save to
// tape, ends the command with BADQUAL, severity F, before anything is
// done (that a restore or listing from tape refuses it too is
// unconfirmed: the manual gives it to a save); /BUFFER_COUNT is
// BUFFQUAL, an informational message that leaves the command's status as
// it was. The rest are accepted, and a disk save set ignores them.
func (c *Context) tapeQualifiers(cmd BackupCommand, op BackupOperation) error {
	toTape := false
	if op == BackupSave && cmd.Output != nil {
		_, toTape = c.tapeSpecifier(*cmd.Output)
	}

	if cmd.ReleaseTape && !toTape {
		return c.badQual("/RELEASE_TAPE")
	}

	if cmd.BufferCount {
		c.Printf("%s\n", BackupLine(vmsdef.BackupBuffQual))
	}

	return nil
}

// badQual ends the command with BADQUAL for the qualifier name, "qualifier
// /RELEASE_TAPE is inconsistent with the operation type", severity F.
func (c *Context) badQual(name string) error {
	c.Printf("%s\n", BackupLine(vmsdef.BackupBadQual, name))

	return vmserrors.InhibitMessage(vmserrors.ConditionError{
		Status: vmsdef.BackupBadQual | stsInhibitMsg,
		Text:   vmsdef.FormatMessage(vmsdef.BackupBadQual, name),
	})
}

// backupVolume refuses /VOLUME, a volume of a disk volume set: on a
// listing BADQUAL, as VMS 7.1 refused it (testdata/inc202's Q01:
// %X10A380EC), and in an image operation, which would take it, as not
// yet supported, since govax has no disk volume sets; in another
// operation BADQUAL (unconfirmed).
func (c *Context) backupVolume(cmd BackupCommand) error {
	switch {
	case !cmd.Volume:
		return nil
	case cmd.Image && !cmd.List:
		return vmserrors.New(vmserrors.GOVAX_NOTYET, "BACKUP/VOLUME")
	}

	return c.badQual("/VOLUME")
}

// backupSyntax is BACKUP's refusal of a /PROTECTION code's letters,
// "%BACKUP-F-SYNTAX, error parsing 'Z'", as CREATE's is: the shared
// message in BACKUP's facility (unconfirmed: the probe gave BACKUP none).
func backupSyntax(part string) error {
	status := uint32(vmsdef.BackupFacility<<16) | vmsdef.LibrarySymbols["SHR$_SYNTAX"]&^7 | 4

	return vmserrors.ConditionError{Status: status, Text: "BACKUP-F-SYNTAX, error parsing '" + part + "'"}
}

// backupOperationErrors are BACKUP's messages for the /SAVE_SET rule's
// errors (BackupOperationFor). LISINPSAV is VMS's; the others are
// govax's (vmsdef's BACKUP messages).
var backupOperationErrors = []struct {
	err  error
	code uint32
}{
	{ErrListNeedsSaveSet, vmsdef.BackupLisInpSav},
	{ErrBothSaveSets, vmsdef.BackupBothSaveSets},
	{ErrCompareToSaveSet, vmsdef.BackupCmpInpSav},
}

// backupOperationFailure is BACKUP's message for err, an error of
// BackupOperationFor.
func backupOperationFailure(err error) error {
	for _, e := range backupOperationErrors {
		if errors.Is(err, e.err) {
			return backupMessage(e.code)
		}
	}

	return err
}

// backupOpenFailure is BACKUP's message for err, an error of
// ReadSaveSet: OPENIN, with RMS's status (and its secondary status) on
// the lines after it, as VMS shows a missing save set
// ("%BACKUP-F-OPENIN, error opening DUA1:[SETS]NONE.BCK; as input",
// "-RMS-E-FNF, file not found"), or NOTSAVESET.
func (c *Context) backupOpenFailure(err error) error {
	var notSaveSet *NotSaveSetError
	if errors.As(err, &notSaveSet) {
		return backupMessage(vmsdef.BackupNotSaveSet, notSaveSet.Name)
	}

	var records *SaveSetRecordsError
	if errors.As(err, &records) {
		return saveSetRecordsFailure(records)
	}

	var openErr *SaveSetOpenError
	if !errors.As(err, &openErr) {
		return err
	}

	// A save set on a device that doesn't exist is PARSE, as VMS 7.1's
	// BACKUP said it (testdata/msg157, F13).
	cond := c.ContainerSession.Condition(openErr.Cause, openErr.Name, "", false)
	if cond.Status == rmsDEV {
		return backupParse(cond)
	}

	// A host save set is named by its path in quotes (D.3).
	if cond.Host {
		openErr.Name = cond.Name
	}

	var fileErr *rms.DCLFileError
	if errors.As(openErr.Cause, &fileErr) {
		var causes []uint32
		if fileErr.Status != 0 {
			causes = append(causes, fileErr.Status)
		}

		if fileErr.STV != 0 && fileErr.STV != fileErr.Status {
			causes = append(causes, fileErr.STV)
		}

		return backupMessageWith(vmsdef.BackupOpenIn, causes, openErr.Name)
	}

	// An error without an RMS status (a device with nothing mounted, a
	// host file that can't be read) follows in the words FileFailure
	// gives it.
	failure := backupMessage(vmsdef.BackupOpenIn, openErr.Name).(vmserrors.ConditionError)
	failure.Text += "\n-" + strings.TrimPrefix(FileFailure(openErr.Cause, openErr.Name).Error(), "%")

	return failure
}

// rmsIRC is RMS$_IRC, "illegal record encountered; VBN or record number
// = !UL", severity F.
var rmsIRC = vmsdef.Symbols["RMS$_IRC"]

// saveSetRecordsFailure is VMS 7.1's refusal of a save set in records of
// the wrong kind (testdata/bck196's B cases; docs/planning/PHASE-196 -
// save sets from elsewhere.md, Decision 2), by its record format and
// record length, then govax's two lines on what the file holds and the
// SET FILE/ATTRIBUTE that repairs it:
//
//   - a format other than fixed: NOTSAVESET;
//   - fixed with a record length of 0: OPENIN, with RMS's IRC for record
//     0, as VMS's RMS refused the read;
//   - fixed with a record length less than the block size: INVBLKSIZE,
//     then INVRECSIZ twice; greater: INVBLKSIZE, then INVRECTYP and
//     INVRECSIZ twice. These are VMS's messages for the blocks it then
//     tried to read, a fixed sequence each time in the probe.
//
// The command's status is the last of VMS's messages, as VMS left it.
func saveSetRecordsFailure(e *SaveSetRecordsError) error {
	var (
		status uint32
		lines  []string
	)

	switch {
	case !e.Fixed:
		status = vmsdef.BackupNotSaveSet
		lines = []string{vmsdef.FormatMessage(status, e.Name)}
	case e.RecordSize == 0:
		status = vmsdef.BackupOpenIn
		lines = []string{vmsdef.FormatMessage(status, e.Name), "-" + vmsdef.FormatMessage(rmsIRC, uint32(0))}
	default:
		status = vmsdef.BackupInvRecSiz
		lines = []string{vmsdef.FormatMessage(vmsdef.BackupInvBlkSize)}

		pair := []uint32{vmsdef.BackupInvRecSiz}
		if int(e.RecordSize) > e.BlockSize {
			pair = []uint32{vmsdef.BackupInvRecTyp, vmsdef.BackupInvRecSiz}
		}

		for range 2 {
			for _, code := range pair {
				lines = append(lines, BackupLine(code))
			}
		}
	}

	size := uint32(e.BlockSize)
	lines = append(lines,
		"-"+vmsdef.FormatMessage(vmsdef.GovaxSaveSetAttr, size),
		"-"+vmsdef.FormatMessage(vmsdef.GovaxRepairAttr, size, size))

	return vmserrors.ConditionError{Status: status | stsInhibitMsg, Text: strings.Join(lines, "\n")}
}

// backupMessage is BACKUP's message code, with its $FAO parameters
// args, as a command's failure: shown as $PUTMSG shows it, with code
// (its message shown) the command's status, as VMS's $STATUS showed
// BACKUP's (%X10A3800C after OPENIN).
func backupMessage(code uint32, args ...any) error {
	return backupMessageWith(code, nil, args...)
}

// backupMessageWith is backupMessage with the conditions causes on the
// lines after it ("-RMS-E-FNF, file not found").
func backupMessageWith(code uint32, causes []uint32, args ...any) error {
	text := vmsdef.FormatMessage(code, args...)
	for _, cause := range causes {
		text += "\n" + ConditionLine(cause)
	}

	return vmserrors.ConditionError{Status: code | stsInhibitMsg, Text: text}
}

// backupParse is BACKUP's failure for a save set on a device that
// doesn't exist, cond the condition RMS gave, as VMS 7.1's said it
// (testdata/msg157's F13 and O17), the save set named as $PARSE
// expanded it:
//
//	%BACKUP-F-PARSE, error opening NOSUCHDEV:[MSG157]Y.BCK;
//	-RMS-F-DEV, error in device name or inappropriate device type for operation
func backupParse(cond rms.FileCondition) error {
	return vmserrors.ConditionError{
		Status: vmsdef.BackupParse | stsInhibitMsg,
		Text:   vmsdef.FormatMessage(vmsdef.BackupParse, cond.Name) + "\n" + conditionLines(cond),
	}
}

// BackupLine is BACKUP's message code as a line of output, with its "%"
// ("%BACKUP-S-CREATED, created DUA1:[R1.B69]ACL.TXT;1"): /LOG's lines
// and the other messages that don't end a command.
func BackupLine(code uint32, args ...any) string {
	return "%" + vmsdef.FormatMessage(code, args...)
}
