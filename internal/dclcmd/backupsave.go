package dclcmd

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/ods2/ondisk"
)

// BACKUP's save (docs/planning/PHASE-69 - backup save sets.md, subtask 11): the
// files the input specifier names on a mounted volume, chosen by the
// input file-selection qualifiers, written into a new save set
// (internal/backup's Writer) as VMS V7.1's BACKUP V6.2 writes one, with
// its messages (testdata/backup69's log, Part 2).
//
// # What's saved
//
// Each element of the input list is searched in turn, taking the device
// and directory the element before it gave when it has none (rms.SaveSearch:
// a directory's entries in order, every version unless one is given, a
// [dir...] search going into each subdirectory where its entry is), and
// each starts a new save set block, as VMS's LIST.BCK shows. Of the
// files found, /EXCLUDE, /BY_OWNER, and /SINCE or /BEFORE (on the date
// /CREATED, /MODIFIED, /EXPIRED, or /BACKUP names, /MODIFIED by default)
// choose; a directory a [dir...] search goes into is saved whatever they
// say (B69NONE.BCK and B69BYO.BCK hold SUB1.DIR and SUB2.DIR), and the
// manual says /EXCLUDE never excludes a directory file. A file marked
// NOBACKUP is saved without its data, with a NOBACKUP notice whether or
// not /LOG is given, unless /IGNORE=NOBACKUP.
//
// # The save set
//
// The summary records the command as DCL hands it to BACKUP: VMS wrote
// /COMMENT="Phase 69's probe, with a comment" as /COMMENT=Phase 69's
// probe, with a comment; govax drops the quotes, uppercases what's
// outside them, and makes each run of blanks one (the last two
// unconfirmed). The user, UIC, time, system version, CPU ID, block and
// group sizes, and buffer count are the process's and the save's; the
// device written on is the output's full name ("_SIMVAX$DUA1:"), and a
// node name is recorded only on a network node, which govax isn't.
// BACKUP's version is VMS 7.1's, V6.2, the BACKUP govax follows.
// /BLOCK_SIZE is 2048 to 65535, rounded up to a multiple of 512 (the
// manual: 10000 is 10240), 32256 by default; /GROUP_SIZE 0 to 100, 10 by
// default; /CRC writes data CRCs, /NOCRC (the default, as VMS 7.1's
// was) none. The save set's file is owned by the process, or by the
// output's /BY_OWNER UIC.
//
// # Messages
//
// With /LOG, COPIED for each file once the save set block holding its
// end is written, HEADCOPIED for a file saved without its data (so every
// NOBACKUP notice comes before them, as in VMS's log). A file another
// process has open for writing is OPENIN with -SYSTEM-W-ACCONFLICT, not
// saved, or with /IGNORE=INTERLOCK saved after an ACCONFLICT warning. An
// input element that finds nothing is SEARCHFAIL with RMS's reason; a
// save that saves no file at all ends NOFILES (both unconfirmed).

// Saving's defaults and limits (the manual's /BLOCK_SIZE and
// /GROUP_SIZE).
const (
	maxGroupSize = 100

	// backupVersion is the BACKUP version a save set records: VMS
	// V7.1's, whose save sets govax's follow.
	backupVersion = "V6.2"
)

// saveSaveSet is a BACKUP save: the input files into the output save set.
func (c *Context) saveSaveSet(cmd BackupCommand) error {
	tape, onTape := c.tapeSpecifier(*cmd.Output)

	summary, err := c.saveSummary(cmd, onTape)
	if err != nil {
		return err
	}

	filter, err := c.saveFilter(cmd)
	if err != nil {
		return err
	}

	if onTape {
		return c.saveToTape(cmd, tape, summary, filter)
	}

	loc, err := c.ContainerSession.LocateOutput(cmd.Output.Text, cmd.Output.Host)
	if denied := hostDenied(err); denied != nil {
		return backupMessageWith(saveSetOpenOut, []uint32{rmsPRV}, denied.MessageName())
	}

	if err != nil {
		// A device that doesn't exist is PARSE (backupParse).
		if cond := c.ContainerSession.Condition(err, cmd.Output.Text, "", true); cond.Status == rmsDEV {
			return backupParse(cond)
		}

		return FileFailure(err, cmd.Output.Text)
	}

	owner, err := c.saveSetOwner(cmd)
	if err != nil {
		return err
	}

	// Backup has checked the code.
	protection, _ := qualifierProtection(cmd.Protection, backupSyntax)

	out, err := c.ContainerSession.CreateSaveSet(loc, rms.SaveSetOptions{BlockSize: int(summary.BlockSize), Owner: &owner, Protection: protection})
	if err != nil {
		if cond := c.ContainerSession.Condition(err, cmd.Output.Text, "", true); cond.Status == rmsDEV {
			return backupParse(cond)
		}

		return backupMessageWith(saveSetOpenOut, fileErrorCauses(err), saveSetDisplayName(c.ContainerSession, loc))
	}

	// The save set is held from here to Finish; a command unwound at a
	// yield point lets it go here.
	defer out.Release()

	summary.Name = saveSetName(out.Name, loc.Host)
	summary.Device = c.writtenOn(out.Physical)

	journal, err := c.saveJournal(cmd, summary, "")
	if err != nil {
		return err
	}

	s, data, err := c.fillSaveSet(cmd, summary, filter, nil, journal)
	if err != nil {
		_ = out.Finish(data)

		return err
	}

	if err := out.Finish(data); err != nil {
		return err
	}

	return s.after(data)
}

// saveOutput is where a save set's blocks go as they're made, besides
// memory: a reel, which may end before the save set does.
type saveOutput interface {
	io.Writer
	backup.VolumeOutput
}

// fillSaveSet saves the command's input files into a save set made in
// memory, its summary summary, its blocks written to out as well when it
// isn't nil, each file recorded in journal when it isn't nil
// (/JOURNAL): the save's progress and the save set's bytes, which are
// nil when the save set couldn't be begun. The journal is written once
// the save set's blocks are, or let go unwritten.
func (c *Context) fillSaveSet(cmd BackupCommand, summary backup.Summary, filter saveFilter, out saveOutput, journal *backupJournal) (*backupSave, []byte, error) {
	var data bytes.Buffer

	var dest io.Writer = &data
	if out != nil {
		dest = io.MultiWriter(&data, out)
	}

	w, err := backup.NewWriter(dest, summary, cmd.WriteCRC)
	if err != nil {
		if journal != nil {
			journal.release()
		}

		return nil, nil, err
	}

	if out != nil {
		w.Volumes = out
	}

	if cmd.image != nil {
		if err := imageRecords(w, cmd.image); err != nil {
			if journal != nil {
				journal.release()
			}

			return nil, nil, err
		}
	}

	s := &backupSave{backupRestore: backupRestore{c: c, log: cmd.Log}, cmd: cmd, filter: filter, w: w, began: vmsdef.Time(time.Now()), journal: journal}
	w.Saved = s.saved

	// JOURNAL is /LOG's alone (testdata/inc202's J01: the save to
	// J2.BCK, without /LOG, didn't say it).
	if journal != nil && cmd.Log {
		s.message(vmsdef.BackupJournal, journal.name)
	}

	previous := ""

	if cmd.image != nil {
		s.imageSearch()
	}

	// A physical save's blocks (backupphysical.go).
	if cmd.physical != nil {
		s.physicalSave()
	}

	for i, input := range cmd.Inputs {
		if cmd.image != nil || cmd.physical != nil {
			break
		}

		if i > 0 {
			if err := w.EndBlock(); err != nil {
				break
			}
		}

		input = stickyDefaults(input, previous)
		previous = input

		s.search(input)
	}

	err = w.Close()

	// A physical save says COPIED for its disk once the save set is
	// written, as VMS 7.1's did (testdata/inc202's P01).
	if err == nil && cmd.physical != nil && cmd.Log {
		s.message(vmsdef.BackupCopied, cmd.physical.shown)
	}

	switch {
	case journal == nil:
	case err == nil:
		journal.finish(s)
	default:
		journal.release()
	}

	return s, data.Bytes(), err
}

// after is what follows a save set's writing, data its bytes: /VERIFY's
// pass, /RECORD's, and the save's end.
func (s *backupSave) after(data []byte) error {
	if s.cmd.Verify {
		s.verifySave(data)
	}

	s.record()
	s.deleteSaved()

	return s.finish()
}

// record is /RECORD's pass, once the save set is written: each file
// saved gets the save's time as its backup date, after
// "%BACKUP-I-STARTRECORD, starting backup date recording pass", as VMS
// 7.1's BACKUP/RECORD said it (testdata/sel139's fixture). A file the
// process may not write keeps its date (unconfirmed: what VMS says).
func (s *backupSave) record() {
	if !s.cmd.Record || len(s.savedFiles) == 0 {
		return
	}

	s.message(vmsdef.BackupStartRecord)

	for _, f := range s.savedFiles {
		_ = f.RecordBackup(s.began)
	}
}

// backupSave is one save's progress.
type backupSave struct {
	backupRestore

	cmd    BackupCommand
	filter saveFilter
	w      *backup.Writer

	// queued are the files written to the save set and not yet reported
	// saved, oldest first: the Writer reports them in the order they
	// were added.
	queued []queuedFile

	// any is set once a file is written.
	any bool

	// lostBegun is set once a file no directory holds is written.
	lostBegun bool

	// refused is set once a file is passed over for the process's
	// protection: NOFILES still ends a save that saved nothing, as VMS
	// 7.1's did after OPENIN.
	refused bool

	// saved are the files written, for /RECORD's pass, and began the
	// time the save began, the backup date it records.
	savedFiles []*rms.SaveFile
	began      uint64

	// written are the files written to the save set, in order, for
	// /VERIFY's pass (verifySave).
	written []queuedFile

	// toDelete are the files /DELETE's pass deletes (backupdelete.go).
	toDelete []string

	// modified are the directories found modified, by their
	// specifications ("DUA2:[A.SUB]"): everything under one is saved
	// (backupincremental.go).
	modified map[string]bool

	// journal is /JOURNAL's journal, nil without it.
	journal *backupJournal
}

// isDeniedErr reports whether err is a refusal by the process's
// protection.
func isDeniedErr(err error) bool {
	_, denied := rms.IsDenied(err)

	return denied
}

// queuedFile is a file waiting for its block to be written: its name
// in messages and whether only its header was saved.
type queuedFile struct {
	name       string
	headerOnly bool
}

// search saves the files input names.
func (s *backupSave) search(input string) {
	// Side: a host input is refused whoever asks (ErrSaveFromHost).
	loc, err := s.c.ContainerSession.Side(input, s.cmd.Input.Host)
	if err == nil && loc.Host {
		err = rms.ErrSaveFromHost
	}

	if err == nil {
		err = s.c.ContainerSession.SaveSearch(input, s.file)
	}

	if err == nil {
		return
	}

	var fileErr *rms.DCLFileError
	if errors.As(err, &fileErr) {
		// A wildcard that matches nothing is no failure of its own: the
		// save ends with NOFILES (finish), as VMS 7.1's did
		// (testdata/msg157, W01).
		if fileErr.Status == rmsFileNotFound && strings.ContainsAny(input, "*%") {
			return
		}

		s.messageWith(vmsdef.BackupSearchFail, fileErrorCauses(err), fileErr.Name)

		return
	}

	failure := BackupLine(vmsdef.BackupSearchFail, strings.ToUpper(input))
	s.c.Printf("%s\n-%s\n", failure, strings.TrimPrefix(FileFailure(err, input).Error(), "%"))
	s.note(vmsdef.BackupSearchFail)
}

// file saves f if the selection takes it.
func (s *backupSave) file(f *rms.SaveFile) error {
	// Between two files the machine may be given up (context.go).
	s.c.yieldPoint()

	a := f.Attributes

	// /INTERCHANGE saves no ACL (VMS 7.1: no ACLSEGMENT attribute in the
	// probe testdata/bck196's D2.BCK, A.TXT's ACL left behind).
	if s.cmd.Interchange {
		a.ACL = nil
	}

	// An image save takes every file, its selection ignored
	// (backupimage.go).
	taken := s.cmd.image != nil || f.Walked || s.filter.takes(a) || s.underModified(f.Name) && s.filter.selects(a, false)

	if a.Directory() {
		s.noteDirectory(f.Name, a)
	}

	if !taken {
		return nil
	}

	if s.cmd.Confirm && !s.confirmed(f.Name) {
		return nil
	}

	var flags backup.RecordFlag
	if a.Directory() {
		flags = backup.RecordDirectory
	}

	// An image save keeps only the header of INDEXF.SYS, BITMAP.SYS,
	// BADBLK.SYS, and BADLOG.SYS, saying nothing of it until
	// HEADCOPIED (rms's image.go).
	noBackup := a.NoBackup() && !s.cmd.IgnoreNoBackup
	headerOnly := noBackup || f.HeaderOnly

	var data []byte

	switch {
	case noBackup:
		// A compare of files with files copies nothing, and says nothing
		// of a file it won't copy (backupcopy.go; unconfirmed).
		if !s.cmd.Compare {
			s.message(vmsdef.BackupNoBackup, f.Name)
		}
	case headerOnly:
	default:
		read, conflict, err := f.Read(s.cmd.IgnoreInterlock)

		switch {
		case err != nil && conflict:
			s.messageWith(vmsdef.BackupOpenIn&^7|2, []uint32{vmsdef.Symbols["SS$_ACCONFLICT"]}, f.Name)

			return nil

		// One the process's protection keeps it from reading: OPENIN
		// over SS$_NOPRIV, not saved (VMS 7.1: docs/planning/PHASE-93 -
		// file protection.md, A.4).
		case isDeniedErr(err):
			s.messageWith(vmsdef.BackupOpenIn&^7|2, []uint32{vmsdef.Symbols["SS$_NOPRIV"]}, f.Name)
			s.refused = true

			return nil
		// Any other failure to read the file: READERR with the reason,
		// and the save goes on to the next file, rather than ending the
		// search. BADBLK.SYS is one such file on a volume whose size isn't
		// a multiple of its cluster: as VMS's INIT does, it maps the
		// partial last cluster, whose blocks past the end of the device
		// can't be read (unconfirmed: what VMS's BACKUP does with it).
		case err != nil:
			if causes := fileErrorCauses(err); len(causes) > 0 {
				s.messageWith(vmsdef.BackupReadErr, causes, f.Name)
			} else {
				s.message(vmsdef.BackupReadErr, f.Name)
				s.c.Printf("-%s\n", strings.TrimPrefix(FileFailure(err, f.Name).Error(), "%"))
			}

			return nil
		case conflict:
			s.message(vmsdef.BackupAccConflict, f.Name)
		}

		data = read
	}

	s.queued = append(s.queued, queuedFile{name: f.Name, headerOnly: headerOnly})
	s.any = true

	// The journal records every file saved but a directory file, as
	// VMS 7.1's did (testdata/inc202's J01: SUB.DIR copied, not
	// journaled).
	if s.journal != nil && !a.Directory() {
		s.journal.file(f.Name, headerOnly)
	}

	if s.cmd.Verify {
		s.written = append(s.written, queuedFile{name: f.Name, headerOnly: headerOnly})
	}

	if s.cmd.Record {
		s.savedFiles = append(s.savedFiles, f)
	}

	if s.cmd.Delete && !a.Directory() && !headerOnly {
		s.toDelete = append(s.toDelete, f.Name)
	}

	dataFlags := flags
	if f.Root {
		dataFlags = 0
	}

	// /RECORD's backup date is in the save set already: each file's
	// record holds the date the pass gives it (VMS 7.1's FULL.BCK,
	// testdata/inc202's I01).
	if s.cmd.Record {
		a.Backup = s.began
	}

	// The files no directory holds, which an image save finds last,
	// start a block (backup.Writer.EndBlock).
	if a.Lost && !s.lostBegun {
		s.lostBegun = true

		if err := s.w.EndBlock(); err != nil {
			return err
		}
	}

	return s.w.AddFile(a, flags, dataFlags, data)
}

// saved is the Writer's report that a file's last record is written.
func (s *backupSave) saved(string) {
	q := s.queued[0]
	s.queued = s.queued[1:]
	s.files++

	if !s.log {
		return
	}

	if q.headerOnly {
		s.message(vmsdef.BackupHeadCopied, q.name)
	} else {
		s.message(vmsdef.BackupCopied, q.name)
	}
}

// messageWith shows one of BACKUP's messages with the conditions causes
// on the lines after it.
func (s *backupSave) messageWith(code uint32, causes []uint32, args ...any) {
	s.message(code, args...)

	for _, cause := range causes {
		s.c.Printf("%s\n", ConditionLine(cause))
	}
}

// note counts code toward the command's status without showing it;
// 0 counts for nothing.
func (r *backupRestore) note(code uint32) {
	if code != 0 && backupSeverityRank(code) > backupSeverityRank(r.status) {
		r.status = code
	}
}

// saveSetOpenOut is OPENOUT as a save ends with it when it can't make
// its save set, severity F, as VMS 7.1's was (%X10A38014:
// testdata/msg157, O17); a file a restore can't make is severity E.
var saveSetOpenOut = vmsdef.BackupOpenOut&^7 | 4

// finish ends a save: NOFILES when the searches found files and none
// was saved (/SINCE=TOMORROW, or the process may read none of them),
// naming the first input specifier as expanded, then the status.
func (s *backupSave) finish() error {
	// The input is named with every version, ";*", as a save takes
	// them: VMS 7.1's "no files selected from DUA1:[PROT93.U]UNONE.DAT;*"
	// (docs/planning/PHASE-93 - file protection.md's probe, Part B).
	if !s.any && (s.status == 0 || s.refused) {
		name := saveSetDisplayName(s.c.ContainerSession, rms.FileLocation{Name: s.cmd.Inputs[0]})
		if strings.HasSuffix(name, ";") {
			name += "*"
		}

		s.message(vmsdef.BackupNoFiles, name)
	}

	if s.status == 0 {
		if s.c.SetStatus != nil {
			s.c.SetStatus(ssNormal | stsInhibitMsg)
		}

		return nil
	}

	return vmserrors.InhibitMessage(vmserrors.ConditionError{
		Status: s.status | stsInhibitMsg, Text: vmsdef.FormatMessage(s.status),
	})
}

// fileErrorCauses are the RMS conditions an error carries for BACKUP's
// message lines ("-RMS-E-DNF, directory not found"), none if it has no
// RMS status.
func fileErrorCauses(err error) []uint32 {
	var fileErr *rms.DCLFileError
	if !errors.As(err, &fileErr) {
		return nil
	}

	var causes []uint32
	if fileErr.Status != 0 {
		causes = append(causes, fileErr.Status)
	}

	if fileErr.STV != 0 && fileErr.STV != fileErr.Status {
		causes = append(causes, fileErr.STV)
	}

	return causes
}

// stickyDefaults gives an input list's element with no device or
// directory of its own the ones the element before it named, as DCL's
// lists of file specifications take them ("[B69]TEXT.TXT,PI.*" is
// [B69]PI.*; unconfirmed for BACKUP, the probe's list naming both).
func stickyDefaults(spec, previous string) string {
	if previous == "" || strings.ContainsAny(spec, ":[<\"/") {
		return spec
	}

	if i := strings.LastIndexAny(previous, "]>"); i >= 0 {
		return previous[:i+1] + spec
	}

	if i := strings.LastIndexByte(previous, ':'); i >= 0 {
		return previous[:i+1] + spec
	}

	return spec
}

// saveSetDisplayName is the name OPENOUT shows for an output save set
// that couldn't be made.
func saveSetDisplayName(s *rms.Session, loc rms.FileLocation) string {
	if loc.Host {
		return loc.Name
	}

	name, err := s.ExpandName(loc.Name)
	if err != nil {
		return strings.ToUpper(loc.Name)
	}

	return name
}

// saveSetName is the save set's name its summary and blocks record: its
// file's name and type, "B69.BCK".
func saveSetName(full string, host bool) string {
	if host {
		return strings.ToUpper(filepath.Base(full))
	}

	if i := strings.LastIndexAny(full, "]>:"); i >= 0 {
		full = full[i+1:]
	}

	name, _, _ := strings.Cut(full, ";")

	return name
}

// writtenOn is the summary's device: the output's physical device's full
// name ("_SIMVAX$DUA1:", as $GETDVI's FULLDEVNAM writes it, with a colon,
// whatever logical name the output was named through), or for a host
// save set govax's HOST in its place.
func (c *Context) writtenOn(device string) string {
	if device == "" {
		device = "HOST"
	}

	if node := c.nodeName(); node != "" {
		return "_" + node + "$" + device + ":"
	}

	return "_" + device + ":"
}

// nodeName is the node's name, "" without a process.
func (c *Context) nodeName() string {
	if c.RTL == nil {
		return ""
	}

	return c.RTL.NodeName
}

// saveSummary is the summary of the save cmd asks for, all but its
// name and device, which the output save set's file gives; onTape says
// the save set goes on a tape, whose default block size is a tape's.
func (c *Context) saveSummary(cmd BackupCommand, onTape bool) (backup.Summary, error) {
	blockSize := backup.DefaultBlockSize
	if onTape {
		blockSize = tapeSaveSetBlockSize
	}

	if cmd.BlockSize != nil {
		n := *cmd.BlockSize
		if n < backup.MinBlockSize || n > backup.MaxBlockSize {
			return backup.Summary{}, backupMessage(vmsdef.BackupInvQuaVal, strconv.Itoa(n), "/BLOCK_SIZE")
		}

		blockSize = min((n+511)&^511, backup.MaxBlockSize)

		// On tape, a whole number of 512-byte blocks: VMS 7.1 wrote 10240
		// for 10000 and 65024 for 65535 (testdata/bck201's W06).
		if onTape {
			blockSize = min(blockSize, maxTapeSaveSetBlockSize)
		}
	}

	// A save set on tape records more buffers than one on disk, VMS
	// 7.1's 39 for 8192-byte blocks (backup.TapeBuffersFor).
	buffers := backup.BuffersFor(blockSize)
	if onTape {
		buffers = backup.TapeBuffersFor(blockSize)
	}

	groupSize := backup.DefaultGroupSize
	if cmd.GroupSize != nil {
		groupSize = *cmd.GroupSize
		if groupSize < 0 || groupSize > maxGroupSize {
			return backup.Summary{}, backupMessage(vmsdef.BackupGroupSize)
		}
	}

	user := "SYSTEM"
	if c.RTL != nil && c.RTL.Process != nil && c.RTL.Process.Username != "" {
		user = c.RTL.Process.Username
	}

	var cpuID uint32
	if c.RTL != nil {
		cpuID = c.RTL.SystemID()
	}

	date := c.now()
	if date == 0 {
		date = vmsdef.Time(time.Now())
	}

	summary := backup.Summary{
		Command:       recordedCommand(cmd.Command),
		Comment:       cmd.Comment,
		UserName:      user,
		UserUIC:       c.processUIC(),
		Date:          date,
		OpSys:         backup.OpSysVAX,
		SystemVersion: corevms.VersionString,
		CPUID:         cpuID,
		BackupVersion: backupVersion,
		BlockSize:     uint32(blockSize),
		GroupSize:     uint16(groupSize),
		Buffers:       uint16(buffers),
	}

	if cmd.image != nil {
		summary.VolumeSetName = cmd.image.SetName
		summary.VolumeCount = 1
	}

	return summary, nil
}

// saveSetOwner is the save set file's owner: the output's /BY_OWNER UIC,
// or the process's.
func (c *Context) saveSetOwner(cmd BackupCommand) (ondisk.Uic, error) {
	if cmd.OutputOwner == nil || strings.TrimSpace(*cmd.OutputOwner) == "" {
		return savedUIC(c.processUIC()), nil
	}

	uic, err := ondisk.ParseUic(*cmd.OutputOwner)
	if err != nil {
		return uic, vmserrors.ConditionError{Status: ssIVIDENT, Text: strings.TrimPrefix(ConditionLine(ssIVIDENT), "-")}
	}

	return uic, nil
}

// recordedCommand is a command line as BACKUP records it: as DCL hands
// it over, its quoted strings' quotes gone ("" a quote), the rest upper
// case, each run of blanks one blank, and none before a qualifier's "/"
// (VMS 7.1: testdata/bck196's E01 and E02, "...8192   /COMMENT=lower_case"
// recorded "...8192/COMMENT=LOWER_CASE", and a continued line's
// "-" then "     /COMMENT" joined the same way).
func recordedCommand(line string) string {
	line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "$"))

	var (
		b      strings.Builder
		quoted bool
		blank  bool
	)

	for i := 0; i < len(line); i++ {
		ch := line[i]

		if !quoted && (ch == ' ' || ch == '\t') {
			blank = true

			continue
		}

		if blank && b.Len() > 0 && (quoted || ch != '/') {
			b.WriteByte(' ')
		}

		blank = false

		switch {
		case ch == '"' && quoted && i+1 < len(line) && line[i+1] == '"':
			b.WriteByte('"')
			i++
		case ch == '"':
			quoted = !quoted
		case quoted:
			b.WriteByte(ch)
		default:
			b.WriteString(strings.ToUpper(string(ch)))
		}
	}

	return b.String()
}

// saveFilter is a save's input file-selection qualifiers, the DCL
// commands' file selection (rms.FileSelection) with BACKUP's default
// date, /MODIFIED, and /SINCE=BACKUP (backupincremental.go).
type saveFilter struct {
	sel rms.FileSelection

	// sinceBackup is /SINCE=BACKUP: each file's date tested against its
	// own backup date.
	sinceBackup bool
}

// saveFilter reads cmd's input file-selection qualifiers.
func (c *Context) saveFilter(cmd BackupCommand) (saveFilter, error) {
	q := cmd.Selection

	sinceBackup := strings.EqualFold(strings.TrimSpace(q.Since), "BACKUP")
	if sinceBackup {
		q.Since = ""
	}

	sel, err := c.FileSelection(q)
	sel.NeverSetBefore = true

	return saveFilter{sel: sel, sinceBackup: sinceBackup}, err
}

// takes reports whether the selection saves a file with attributes a. A
// directory /EXCLUDE names is still saved, so that what is below it may
// be. /BACKUP's /BEFORE also takes a file never backed up, and its
// /SINCE never does (the manual's /BACKUP): BACKUP's NeverSetBefore.
func (f saveFilter) takes(a backup.Attributes) bool {
	return f.selects(a, true)
}

// selects is takes, the dates tested only when dated is true (a file
// under a modified directory is taken whatever its dates:
// backupincremental.go).
func (f saveFilter) selects(a backup.Attributes, dated bool) bool {
	dir, rest, _ := rms.SplitDirectory(a.Name)
	name, version, _ := strings.Cut(rest, ";")
	name, typ, _ := strings.Cut(name, ".")

	file := rms.SelectFile{
		Dirs: rms.DirectoryComponents(dir), Name: name, Type: typ, Version: version,
		Owner: a.Owner, Created: a.Created, Revised: a.Revised, Expires: a.Expires, Backup: a.Backup,
	}

	sel := f.sel
	if a.Directory() {
		sel.Exclude = nil
	}

	if !dated {
		sel.Since, sel.Before = 0, 0

		return sel.Selects(file)
	}

	if f.sinceBackup && !changedSinceBackup(file, sel.Date) {
		return false
	}

	return sel.Selects(file)
}
