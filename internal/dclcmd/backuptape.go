package dclcmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/corevms"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// BACKUP's save sets on tape (docs/planning/PHASE-201 - BACKUP on
// tape.md). A specifier on a tape drive, "MUA1:A1.BCK" or
// "TAPE$BCK001:A1.BCK", is a save set whether or not it says /SAVE_SET,
// the file name after the device the save set's name. BACKUP mounts the
// tape itself, foreign, as VMS 7.1's did (testdata/bck201): a private
// mount whose label is the one BACKUP asks for, "%MOUNT-I-MOUNTED, BCK001
// mounted on _SIMVAX$MUA1:" even before the reel's own label is read,
// and leaves it mounted when the command ends, as VMS's did, so the next
// BACKUP to the drive prints nothing of a mount. Then it reads the reel's
// labels, and its own label processing writes the save set
// (rms/tapesaveset.go).
//
// The label asked for is the output's /LABEL, else the first six
// characters of the save set's name: VMS 7.1 took WEEKLY2.BCK for a reel
// labeled WEEKLY, and refused OTHER.BCK on one labeled BCK001
// (testdata/bck201's W02 and W05). That a name's type isn't part of it,
// "A1" for A1.BCK, is unconfirmed: the probe's names were six characters
// or more, or came with /LABEL.

// tapeSaveSetBlockSize is a save set's block size on tape when
// /BLOCK_SIZE isn't given: 8192, as VMS 7.1's BACKUP wrote
// (testdata/tp197's saveset.tap).
const tapeSaveSetBlockSize = 8192

// maxTapeSaveSetBlockSize is the largest block a save set on tape has:
// 65024, 127 blocks of 512 bytes, what VMS 7.1 wrote for
// /BLOCK_SIZE=65535 (testdata/bck201's W06).
const maxTapeSaveSetBlockSize = 65024

// backupTape is a BACKUP specifier on a tape drive.
type backupTape struct {
	// physical is the drive's name ("MUA1"), drive its device record.
	physical string
	drive    *iodev.Device

	// name is the save set's name, upper case, without a directory or a
	// version ("A1.BCK"); "" when the specifier gives none.
	name string

	// owner is the output's /BY_OWNER UIC, the volume's owner while
	// BACKUP's mount stands, when hasOwner.
	owner    uint32
	hasOwner bool

	// logical is the logical name that BACKUP's mount defines for the
	// tape, "" for MOUNT's own, TAPE$label (settleReel's NEW).
	logical string

	// blockSize is a save's block size, which BACKUP's own mount makes
	// the drive's buffer size, as VMS 7.1's did (testdata/bck201's W01:
	// 8192 after BACKUP, mounted or not, where a MOUNT/FOREIGN the user
	// made keeps its 512, W08); 0 for a read, whose mount keeps MOUNT's
	// default (unconfirmed).
	blockSize uint32
}

// updateTapeDevice brings the record of the tape drive physical up to
// date with its unit, where a process's services are.
func (c *Context) updateTapeDevice(physical string) {
	if c.RTL != nil {
		c.RTL.UpdateTapeDevice(physical)
	}
}

// tapeSpecifier is spec's tape drive and save set name, when spec names
// a tape drive.
func (c *Context) tapeSpecifier(spec BackupSpecifier) (backupTape, bool) {
	if spec.Host || strings.Contains(spec.Text, "::") {
		return backupTape{}, false
	}

	device, rest, found := strings.Cut(strings.TrimSpace(spec.Text), ":")
	if !found || device == "" {
		return backupTape{}, false
	}

	physical, err := c.mountDevice(c.ResolveUnit(device))
	if err != nil {
		return backupTape{}, false
	}

	d, tape := c.tapeDrive(physical)
	if !tape {
		return backupTape{}, false
	}

	// A tape has no directories: "[000000]" is how VMS names a save set
	// on one (NOT1STVOL's "MUA1:[000000]MV.BCK;").
	name := strings.ToUpper(strings.TrimSpace(rest))
	if i := strings.LastIndexAny(name, "]>"); i >= 0 {
		name = name[i+1:]
	}

	name, _, _ = strings.Cut(name, ";")

	return backupTape{physical: physical, drive: d, name: name}, true
}

// label is the volume label BACKUP asks for: spec's /LABEL, else the
// save set name's first six characters (this file's comment).
func (t backupTape) label(spec BackupSpecifier) string {
	label := ""
	if len(spec.Label) > 0 {
		label = spec.Label[0]
	} else {
		label, _, _ = strings.Cut(t.name, ".")
	}

	label = strings.ToUpper(strings.TrimSpace(label))
	if len(label) > 6 {
		label = label[:6]
	}

	return label
}

// mountForBackup mounts the tape in t's drive foreign for BACKUP, as
// label, or as the reel's own label when label is "", unless it is
// mounted foreign already, and says MOUNTED: the label it was mounted
// as, else shown (a reel with no label of its own). With a need, an
// empty drive is waited on until a reel is loaded, as MOUNT/FOREIGN
// waits (waitForReel), the need saying what the vault is to load
// (backupNeed); with none, an empty drive fails the mount. A labeled mount, the user's own, is refused
// (unconfirmed: VMS 7.1's BACKUP failed with an access violation
// writing to one, testdata/bck201's W08).
func (c *Context) mountForBackup(t backupTape, label, shown string, need *corevms.VaultNeed) error {
	if m, mounted := c.Mounts.TapeMounted(t.physical); mounted {
		if !m.Foreign {
			return mountFailure(vmserrors.MOUNT_DEVMOUNT)
		}

		return nil
	}

	q := MountQualifiers{Write: true, Foreign: true, Assist: true, BlockSize: t.blockSize}
	if t.hasOwner {
		q.Owner, q.HasOwner = security.UIC(t.owner), true
	}

	err := c.mountTape(t.drive, t.physical, label, t.logical, q, rms.MountPrivate)
	if err != nil && need != nil {
		err = c.waitForReel(t.drive, t.physical, label, t.logical, q, rms.MountPrivate, err, need)
	}

	if err != nil {
		return err
	}

	if m, _ := c.Mounts.TapeMounted(t.physical); m.Label != "" {
		shown = m.Label
	}

	c.Printf("%%%s\n", vmserrors.New(vmserrors.MOUNT_MOUNTED, shown, c.driveName(t.physical)))

	return nil
}

// backupNeed is what BACKUP's wait for a reel in t's drive needs, for
// the vault (corevms's vaultneed.go): the volume labeled label, the save
// set's volume volume, to be written (a save, which may begin a new
// reel) or read (a restore, a listing, or a compare).
func (t backupTape) backupNeed(label string, volume int, write bool) *corevms.VaultNeed {
	return &corevms.VaultNeed{
		Kind: corevms.VaultMount, Device: t.physical, Label: label,
		Write: write, Create: write, SaveSet: t.name, Volume: volume,
	}
}

// tapePlace is where and as what a save set goes on a reel: the volume's
// label, whether the reel is begun anew (/REWIND, or OVERWRITE's
// answer), and the label HDR1 gives as the file set.
type tapePlace struct {
	label   string
	rewind  bool
	fileSet string

	// volume is the save set's volume the reel is for, from 1 (0 is 1),
	// and next, for a volume after the first, how NEW's next reel is
	// waited for (loadNextReel).
	volume int
	next   func() error
}

// number is p's volume number.
func (p tapePlace) number() int { return max(p.volume, 1) }

// tapeReply is an answer to BACKUP's question about a reel.
type tapeReply int

const (
	tapeQuit tapeReply = iota
	tapeNew
	tapeOverwrite
)

// tapeReplies are the answers' words. An abbreviation answers too
// (unconfirmed: the probe typed each in full).
var tapeReplies = []struct {
	word  string
	reply tapeReply
}{{"QUIT", tapeQuit}, {"NEW", tapeNew}, {"OVERWRITE", tapeOverwrite}}

// tapeAnswer reads text as an answer, OVERWRITE one only when
// overwrite says it was offered.
func tapeAnswer(text string, overwrite bool) (tapeReply, bool) {
	text = strings.ToUpper(strings.TrimSpace(text))
	if text == "" {
		return tapeQuit, false
	}

	for _, r := range tapeReplies {
		if (r.reply != tapeOverwrite || overwrite) && strings.HasPrefix(r.word, text) {
			return r.reply, true
		}
	}

	return tapeQuit, false
}

// reelTrouble is MOUNTERR's reason the reel won't do for p, "" when it
// will: its label isn't p's (backupLabelMatches; an unlabeled reel's
// never is), or, to begin
// it anew, its first file hasn't expired, as VMS 7.1 checked it
// (testdata/bck201's W01, W04). /IGNORE=LABEL_PROCESSING checks neither.
func (c *Context) reelTrouble(cmd BackupCommand, labels rms.TapeLabels, p tapePlace) string {
	switch {
	case cmd.IgnoreLabel:
		return ""
	case !labels.Labeled() || !labelWanted(cmd, labels.Volume.ID, p):
		return vmsdef.BackupLabelMismatch
	case p.rewind && labels.First != nil && c.today().Before(labels.First.Expires):
		return vmsdef.BackupUnexpired
	}

	return ""
}

// labelWanted reports whether a reel labeled volume will do for p: its
// label matches p's (backupLabelMatches), or, for the save set's first
// volume, any label /LABEL's list gives, as the manual says (unconfirmed:
// the probe gave lists of one).
func labelWanted(cmd BackupCommand, volume string, p tapePlace) bool {
	if backupLabelMatches(volume, p.label) {
		return true
	}

	if p.number() == 1 && cmd.Output != nil {
		for _, label := range cmd.Output.Label {
			if backupLabelMatches(volume, strings.TrimSpace(label)) {
				return true
			}
		}
	}

	return false
}

// askAboutReel is MOUNTERR for the reel in t's drive, the save set's
// volume volume, with its reason, and the question after it: "specify option
// (QUIT, NEW tape or OVERWRITE tape)", without OVERWRITE for a reel not
// yet expired. With /ASSIST, the default, the operators are asked
// (askOperators) when one is enabled for TAPES; otherwise the question
// is asked at the terminal, at the prompt "BACKUP> ". An answer that
// isn't one gets the question again (unconfirmed). With no terminal to
// ask at (a batch job no operator can answer) or at the terminal's end
// of file (Ctrl/Z) the answer is QUIT (unconfirmed).
func (c *Context) askAboutReel(cmd BackupCommand, t backupTape, reason string, volume int) (tapeReply, error) {
	device := strings.TrimSuffix(c.driveName(t.physical), ":")
	mountErr := BackupLine(vmsdef.BackupMountErr, volume, device)

	overwrite := reason == vmsdef.BackupLabelMismatch

	question := vmsdef.BackupAskNew
	if overwrite {
		question = vmsdef.BackupAskOverwrite
	}

	c.Printf("%s\n%s\n", mountErr, reason)

	if c.assistBackup(cmd) {
		return c.askOperators([]string{mountErr, reason, question}, overwrite)
	}

	for {
		c.Printf("%s\n", question)

		if c.AskConfirm == nil {
			return tapeQuit, nil
		}

		text, ok := c.AskConfirm(vmsdef.BackupPrompt)
		if !ok {
			return tapeQuit, nil
		}

		if reply, ok := tapeAnswer(text, overwrite); ok {
			return reply, nil
		}
	}
}

// assistBackup reports whether BACKUP's question goes to the operators:
// /ASSIST, the default, a process that can wait for them (Context.Wait),
// and an operator enabled for TAPES. The console of a single-user system
// asks at the terminal, as nothing else runs there to answer, and so
// does an interactive process no operator can answer (unconfirmed: what
// VMS's BACKUP does with no operator).
func (c *Context) assistBackup(cmd BackupCommand) bool {
	switch {
	case cmd.NoAssist, c.RTL == nil, c.Wait == nil:
		return false
	case !c.RTL.Multiuser() && c.interactive():
		return false
	}

	return c.RTL.TapeRequestCovered()
}

// askOperators puts BACKUP's question, lines (MOUNTERR, its reason, and
// the question), to the TAPES operators and waits, the other processes
// running, for the answer, as VMS 7.1's BACKUP did (testdata/bck201's
// M04): the user is told OPERASSIST, then the operator's reply,
// OPREPLY, "operator reply is "OVERWRITE"". REPLY/PENDING waits on;
// REPLY/ABORT is QUIT; a reply that isn't an answer asks anew
// (unconfirmed, both). A Ctrl/Y gives the request up (errMountCanceled,
// $STATUS left as it was), and a forced exit ends BACKUP with the exit's
// status.
func (c *Context) askOperators(lines []string, overwrite bool) (tapeReply, error) {
	c.Printf("%s\n", BackupLine(vmsdef.BackupOperAssist))

	for {
		request := c.RTL.TapeRequest(nil, lines...)
		if request == nil {
			return tapeQuit, nil
		}

		reply, answered, err := c.awaitTapeReply(request, overwrite)
		if err != nil || answered {
			return reply, err
		}
	}
}

// awaitTapeReply waits for request's answer: answered is false when the
// operator's reply wasn't one, and the question is to be asked anew.
func (c *Context) awaitTapeReply(request *corevms.OperatorRequest, overwrite bool) (reply tapeReply, answered bool, err error) {
	for {
		_, interrupted := c.Wait(request.Answered, assistWait)
		if interrupted {
			c.RTL.EndMountRequest(request, false)

			if c.ForcedExit != nil {
				if st, forced := c.ForcedExit(); forced {
					return tapeQuit, true, c.forcedBackupEnd(st)
				}
			}

			return tapeQuit, true, errMountCanceled
		}

		for _, ans := range request.TakeAnswers() {
			if ans.Kind == corevms.OperatorPending {
				continue
			}

			c.Printf("%s\n", BackupLine(vmsdef.BackupOpReply, ans.Reply))

			if ans.Kind == corevms.OperatorAbort {
				return tapeQuit, true, nil
			}

			reply, ok := tapeAnswer(ans.Reply, overwrite)

			return reply, ok, nil
		}
	}
}

// forcedBackupEnd ends a BACKUP a forced exit ended while it waited for
// an operator, as MOUNT's assisted mount ends (assistance.forced): the
// exit's status shown and made $STATUS, without STS$M_INHIB_MSG.
func (c *Context) forcedBackupEnd(status uint32) error {
	text := strings.TrimPrefix(ConditionLine(status), "-")
	c.Printf("%%%s\n", text)
	c.setStatus(status)

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: status, Text: text})
}

// settleReel checks the reel in t's drive for p, asking what to do when
// it won't do, until it will: QUIT dismounts the tape, unloading the
// reel, and ends the command with ABORT; NEW unloads it and waits for
// the next reel, which BACKUP mounts and checks in turn; OVERWRITE
// with /REWIND begins the reel anew as p's label (LBLOVRWRITE, then
// MOUNTED again). OVERWRITE without /REWIND only lets BACKUP past the
// check: the save set is appended to the volume on the reel, and a reel
// that isn't ANSI has none, LABELERR and NOTANSI before any file is
// read, as VMS 7.1's said (testdata/bck201's W03, its fourth run). On a
// labeled reel of another label, the save set is appended to that
// volume, its label HDR1's file set (unconfirmed).
// ownLabel says the reel's own label is the volume's (/EXACT_ORDER
// without /LABEL). It settles p's file set: p's label on a reel begun
// anew, else the reel's.
func (c *Context) settleReel(cmd BackupCommand, t backupTape, p *tapePlace, ownLabel bool) error {
	for {
		labels, err := c.Mounts.ReadTapeLabels(t.physical)
		if err != nil {
			return c.tapeWriteFailure(t, err)
		}

		// BACKUP senses the drive once it has read the reel's labels: a
		// reel that it then writes nothing on is left at the density that
		// a sense reports, PE 1600, as VMS 7.1's were after QUIT and after
		// a refused OVERWRITE (testdata/bck201's W01 to W03;
		// rms.TapeDensity). The writes set it (rms's saveSetPlace). Nor
		// does the drive report BOT after the read, as VMS 7.1's didn't
		// after the refused OVERWRITE (W03), though ReadTapeLabels leaves
		// the tape rewound.
		u := c.Mounts.TapeUnit(t.physical)
		u.Sensed()
		u.HideBOT()

		if ownLabel && labels.Labeled() {
			p.label = labels.Volume.ID
		}

		reason := c.reelTrouble(cmd, labels, *p)
		if reason == "" {
			p.fileSet = p.label
			if !p.rewind && labels.Labeled() {
				p.fileSet = labels.Volume.ID
			}

			c.densityWarning(t, *p)

			return nil
		}

		reply, err := c.askAboutReel(cmd, t, reason, p.number())
		if err != nil {
			return err
		}

		switch reply {
		case tapeQuit:
			_ = c.dismountTape(t.drive, t.physical, false)

			return backupMessage(vmsdef.BackupAbort)
		case tapeOverwrite:
			if !p.rewind {
				if !labels.Labeled() {
					return c.notANSI(t)
				}

				p.fileSet = labels.Volume.ID

				return nil
			}

			// The old label is padded to 12 characters and the new to 6,
			// as VMS 7.1 wrote "NON-ANSI    " and "OTHER " (W03).
			old := vmsdef.BackupNonANSI
			if labels.Labeled() {
				old = fmt.Sprintf("%-12s", labels.Volume.ID) // unconfirmed: the probe overwrote unlabeled reels
			}

			c.Printf("%s\n\n", BackupLine(vmsdef.BackupLblOvrwrite, old, fmt.Sprintf("%-6s", p.label)))
			c.densityWarning(t, *p)
			c.Printf("%%%s\n", vmserrors.New(vmserrors.MOUNT_MOUNTED, p.label, c.driveName(t.physical)))

			// The tape is mounted as its new label from now on, its
			// logical name kept: VOLNAM OTHER, LOGVOLNAM TAPE$WEEKLY
			// after W03's OVERWRITE of the reel mounted as MONTHL.
			c.Mounts.SetTapeMountLabel(t.physical, p.label)
			t.drive.VolName = p.label

			p.rewind, p.fileSet = true, p.label

			return nil
		case tapeNew:
			// The reel loaded for NEW keeps the first mount's logical
			// name, as VMS 7.1's did: TAPE$WEEKLY for the reel mounted as
			// MONTHL after it (testdata/bck201's W03). A save set's next
			// volume gets a name of its own (M01's TAPE$MV0002).
			if m, mounted := c.Mounts.TapeMounted(t.physical); mounted && t.logical == "" {
				t.logical = m.LogicalName
			}

			_ = c.dismountTape(t.drive, t.physical, false)

			if p.next != nil {
				if err := p.next(); err != nil {
					return err
				}

				continue
			}

			mountAs := p.label
			if ownLabel {
				mountAs = ""
			}

			if err := c.mountForBackup(t, mountAs, p.label, t.backupNeed(p.label, p.number(), true)); err != nil {
				return err
			}
		}
	}
}

// densityWarning is DENSITY's warning for a volume of the save set
// after its first, about to be begun (backupvolumes.go).
func (c *Context) densityWarning(t backupTape, p tapePlace) {
	if p.number() > 1 {
		c.Printf("%s\n", BackupLine(vmsdef.BackupDensity, t.densityName()))
	}
}

// saveToTape is a save to the save set on tape t, its summary and
// filter made: the tape qualifiers checked (tapeOptions), the tape
// mounted, the reel checked (settleReel), the save set filled and
// written, and with /RELEASE_TAPE the tape dismounted and the reel
// unloaded, as VMS 7.1's did (testdata/bck201's W09).
func (c *Context) saveToTape(cmd BackupCommand, t backupTape, summary backup.Summary, filter saveFilter) error {
	if cmd.ExactOrder && cmd.IgnoreLabel {
		return backupMessage(vmsdef.BackupInconQuals, "/EXACT_ORDER", "/IGNORE=LABEL_PROCESSING")
	}

	opts, err := c.tapeOptions(cmd)
	if err != nil {
		return err
	}

	t.owner, t.hasOwner = opts.owner, opts.hasOwner
	t.blockSize = summary.BlockSize

	p := tapePlace{label: t.label(*cmd.Output), rewind: cmd.Output.Rewind}

	// /IGNORE=LABEL_PROCESSING mounts the reel as its own label, as VMS
	// 7.1's did (testdata/bck201's W04: EXP001 mounted, EXP002 asked
	// for and written); /EXACT_ORDER without /LABEL takes the reel's
	// label as the volume's (W10).
	ownLabel := cmd.ExactOrder && len(cmd.Output.Label) == 0

	mountAs := p.label
	if ownLabel || cmd.IgnoreLabel {
		mountAs = ""
	}

	if err := c.mountForBackup(t, mountAs, p.label, t.backupNeed(p.label, 1, true)); err != nil {
		return err
	}

	if err := c.settleReel(cmd, t, &p, ownLabel); err != nil {
		return err
	}

	summary.Name = t.name
	summary.Device = c.writtenOn(t.physical)

	w := rms.TapeSaveSetWrite{
		Name:      t.name,
		Rewind:    p.rewind,
		FileSet:   p.fileSet,
		BlockSize: int(summary.BlockSize),
		Today:     c.today(),
		Expires:   opts.expires,
	}

	// A volume begun anew under /PROTECTION is a protected one; the save
	// set's HDR1 keeps a blank accessibility (volumeLabels).
	w.Volume, w.Protection = opts.volumeLabels(p.label)

	// The journal is opened before the save set is begun, so that one
	// that can't be leaves the reel as it was.
	journal, err := c.saveJournal(cmd, summary, p.label)
	if err != nil {
		return err
	}

	sw, err := c.Mounts.BeginTapeSaveSet(t.physical, w)
	if err != nil {
		if journal != nil {
			journal.release()
		}

		return c.tapeWriteFailure(t, err)
	}

	volumes := &tapeSaveVolumes{c: c, cmd: cmd, t: t, w: sw, opts: opts, label: p.label, volume: 1, journal: journal}

	s, data, err := c.fillSaveSet(cmd, summary, filter, volumes, journal)
	if s != nil {
		for _, code := range volumes.noted {
			s.note(code)
		}
	}

	if err != nil {
		return c.tapeWriteFailure(t, err)
	}

	if _, err := sw.Close(); err != nil {
		return c.tapeWriteFailure(t, err)
	}

	err = s.after(data)

	if cmd.ReleaseTape {
		_ = c.dismountTape(t.drive, t.physical, false)
	}

	return err
}

// tapeSaveOptions are a save to tape's qualifiers, read and checked.
type tapeSaveOptions struct {
	// expires is /TAPE_EXPIRATION's date, zero for none (today).
	expires ansilabel.Date

	// owner is /BY_OWNER's UIC, when hasOwner.
	owner    uint32
	hasOwner bool

	// protected says /PROTECTION was given: a volume begun anew gets a
	// VOL2 with volumeOwner (/BY_OWNER's UIC, else the process's) and
	// protection, a VMS protection mask.
	protected   bool
	volumeOwner uint32
	protection  uint16
}

// tapeOptions reads cmd's tape qualifiers for a save to tape. A value
// BACKUP can't use is INVQUAVAL, as W06's block sizes were; for
// /DENSITY and /TAPE_EXPIRATION that is unconfirmed. /DENSITY is DEFAULT
// or one of MOUNT's densities, 800, 1600, or 6250, and changes nothing
// more: simh's TU81 reports GCR 6250 after any write at BOT whatever
// was asked (rms.TapeDensity), and VMS 7.1 took /DENSITY=1600 for a save
// set appended without a word (W05).
func (c *Context) tapeOptions(cmd BackupCommand) (tapeSaveOptions, error) {
	var o tapeSaveOptions

	if d := strings.ToUpper(strings.TrimSpace(cmd.Density)); d != "" && d != "DEFAULT" {
		n, err := strconv.ParseUint(d, 10, 32)
		if _, known := tapeDensityCodes[uint32(n)]; err != nil || !known {
			return o, backupMessage(vmsdef.BackupInvQuaVal, cmd.Density, "/DENSITY")
		}
	}

	if text := strings.TrimSpace(cmd.TapeExpiration); text != "" {
		when, ok := c.parseTime(text)
		if !ok {
			return o, backupMessage(vmsdef.BackupInvQuaVal, cmd.TapeExpiration, "/TAPE_EXPIRATION")
		}

		o.expires = ansilabel.DateOf(vmsdef.GoTime(when))
	}

	// /BY_OWNER with a UIC makes it the volume's owner, OWNUIC [200,201]
	// while BACKUP's mount stood (W05).
	if cmd.OutputOwner != nil && strings.TrimSpace(*cmd.OutputOwner) != "" {
		uic, err := c.saveSetOwner(cmd)
		if err != nil {
			return o, err
		}

		o.owner, o.hasOwner = uint32(uic.Group)<<16|uint32(uic.Member), true
	}

	if code, _ := qualifierProtection(cmd.Protection, backupSyntax); code != "" {
		base := security.Protection(security.NoAccess)
		if c.RTL != nil && c.RTL.Process != nil {
			base = security.Protection(c.RTL.Process.DefaultProtection)
		}

		p, err := security.ParseProtection(code, base)
		if err != nil {
			return o, backupSyntax(code)
		}

		// The system and the owner always have read and write access to a
		// tape, as INITIALIZE/PROTECTION gives them (tapeinit.go).
		for _, cat := range []security.Category{security.System, security.Owner} {
			p = p.With(cat, p.Allows(cat)|security.Read|security.Write)
		}

		o.protected, o.protection = true, uint16(p)

		o.volumeOwner = c.processUIC()
		if o.hasOwner {
			o.volumeOwner = o.owner
		}
	}

	return o, nil
}

// notANSI is BACKUP's failure for a save set to be appended to t's
// reel, which holds no ANSI volume (testdata/bck201's W03):
//
//	%BACKUP-F-LABELERR, error in tape label processing on MUA1:[000000]MONTHLY.BCK;
//	-BACKUP-F-NOTANSI, tape is not valid ANSI format
func (c *Context) notANSI(t backupTape) error {
	return backupMessageWith(vmsdef.BackupLabelErr, []uint32{vmsdef.BackupNotANSI}, t.shownName())
}

// shownName is t's save set as BACKUP's messages name it,
// "MUA1:[000000]A1.BCK;", a blank name "." ("MUA1:[000000].;", as VMS
// 7.1 named a listing of the drive alone, testdata/bck201's first run).
func (t backupTape) shownName() string {
	name := t.name
	if name == "" {
		name = "."
	}

	return t.physical + ":[000000]" + name + ";"
}

// saveSetInputs are the input save sets of a listing, a restore, or a
// compare: the one file a disk save set is (ReadSaveSet), or the save
// sets on tape the input names (tapeInputs), every one that matches for
// a listing (all), the first for the others. Its error is BACKUP's
// message.
//
// A restore or a compare takes a physical save set only with /PHYSICAL,
// and with it only a physical save set: PHYSET and NONPHYSET, as VMS
// 7.1's were (testdata/inc202's P01). A listing lists either.
func (c *Context) saveSetInputs(cmd BackupCommand, all bool) ([]*SaveSetInput, error) {
	ins, err := c.readSaveSetInputs(cmd, all)
	if err != nil || all {
		return ins, err
	}

	switch physical := ins[0].Set.Physical != nil; {
	case physical && !cmd.Physical:
		return nil, backupMessage(vmsdef.BackupPhySet)
	case !physical && cmd.Physical:
		return nil, backupMessage(vmsdef.BackupNonPhySet)
	}

	return ins, nil
}

// readSaveSetInputs reads saveSetInputs' save sets.
func (c *Context) readSaveSetInputs(cmd BackupCommand, all bool) ([]*SaveSetInput, error) {
	t, onTape := c.tapeSpecifier(cmd.Input)
	if !onTape {
		in, err := c.ReadSaveSet(cmd.Input, backup.Options{CheckCRC: cmd.CheckCRC})
		if err != nil {
			return nil, c.backupOpenFailure(err)
		}

		return []*SaveSetInput{in}, nil
	}

	return c.tapeInputs(cmd, t, all)
}

// tapeInputs reads the save sets on tape t that its name matches, as VMS
// 7.1's BACKUP read them (testdata/bck201's R01 to R03).
//
//   - BACKUP mounts the tape foreign as the reel's own label, unless it
//     is mounted already, and leaves it mounted, as a save does
//     (mountForBackup).
//   - With /REWIND the search starts at the volume's first file, without
//     it where the tape is, forward only (rms.ReadTapeSaveSets): a save
//     set the tape has passed is "%BACKUP-F-OPENIN, error opening
//     MUA1:[000000]A1.BCK; as input", "-SYSTEM-W-NOSUCHFILE, no such
//     file", as one that isn't there is.
//   - A listing of a wildcard, "*.BCK", lists every save set that
//     matches; a name lists the first by it, and the drive alone,
//     "MUA1:", the first save set the search finds (R01). A restore or a
//     compare takes the first that matches (unconfirmed for a wildcard).
//   - A reel with no ANSI volume labels is LABELERR and NOTANSI.
//   - The input's /LABEL isn't checked (unconfirmed: the probe gave it
//     none).
func (c *Context) tapeInputs(cmd BackupCommand, t backupTape, all bool) ([]*SaveSetInput, error) {
	if err := c.mountForBackup(t, "", "", t.backupNeed(t.label(cmd.Input), 1, false)); err != nil {
		return nil, err
	}

	wild := strings.ContainsAny(t.name, "*%")
	want := func(name string) bool { return t.name == "" || rms.WildMatch(t.name, strings.ToUpper(name)) }

	read, err := c.Mounts.ReadTapeSaveSets(t.physical, cmd.Input.Rewind, want, all && wild)

	switch {
	case errors.Is(err, rms.ErrTapeNotANSI):
		return nil, c.notANSI(t)
	case errors.Is(err, rms.ErrTapeNotLoaded):
		return nil, backupMessageWith(vmsdef.BackupOpenIn, []uint32{ssMedOfl}, t.shownName())
	case err != nil:
		return nil, err
	case len(read) == 0:
		return nil, backupMessageWith(vmsdef.BackupOpenIn, []uint32{ssNoSuchFile}, t.shownName())
	}

	ins := make([]*SaveSetInput, 0, len(read))

	for _, r := range read {
		in, err := c.tapeInput(cmd, t, r)
		if err != nil {
			return nil, err
		}

		ins = append(ins, in)
	}

	return ins, nil
}

// tapeInput is the save set whose section r was read from t's reel. One
// that goes on on another volume reads it when its user is ready
// (SaveSetInput's next, readNextSection). One read from a later volume
// alone is NOT1STVOL's warning, "MUA1:[000000]MV.BCK; is not the start
// of a save set", as VMS 7.1 gave it (testdata/bck201's M02 and M04);
// what the volume holds of files whose attributes were on an earlier
// one is passed over.
func (c *Context) tapeInput(cmd BackupCommand, t backupTape, r rms.TapeSaveSetRead) (*SaveSetInput, error) {
	name := t.physical + ":[000000]" + strings.TrimSpace(r.Header.FileID) + ";"
	opts := backup.Options{CheckCRC: cmd.CheckCRC}
	sections := [][]byte{r.Blocks}

	set, err := backup.ReadVolumes(sections, opts)
	if errors.Is(err, backup.ErrNotSaveSet) {
		return nil, backupMessage(vmsdef.BackupNotSaveSet, name)
	}

	if err != nil {
		return nil, err
	}

	in := &SaveSetInput{Name: name, Expanded: name, Set: set, volume: max(set.Volume, 1)}

	if in.volume > 1 {
		c.Printf("%s\n", BackupLine(vmsdef.BackupNot1stVol, name))
		in.warning = vmsdef.BackupNot1stVol
	}

	if r.Continues {
		last := r.Header
		in.next = func() error { return c.readNextSection(cmd, t, in, &sections, &last) }
	}

	return in, nil
}

// tapeWriteFailure is BACKUP's OPENOUT for a save set on t that can't be
// written, err the reason: the reel write-locked (SS$_WRITLCK) or the
// drive empty (SS$_MEDOFL). What VMS 7.1 says is unconfirmed.
func (c *Context) tapeWriteFailure(t backupTape, err error) error {
	var causes []uint32

	switch {
	case errors.Is(err, rms.ErrTapeWriteLocked):
		causes = []uint32{ssWRITLCK}
	case errors.Is(err, rms.ErrTapeNotLoaded):
		causes = []uint32{ssMedOfl}
	case errors.Is(err, rms.ErrTapeNotANSI):
		return c.notANSI(t)
	}

	if len(causes) == 0 {
		return err
	}

	return backupMessageWith(saveSetOpenOut, causes, t.physical+":"+t.name+";")
}
