package dclcmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// A save set across reels (docs/planning/PHASE-201 - BACKUP on
// tape.md, subtask 6), as VMS 7.1's BACKUP wrote and read MV.BCK across
// two reels of a million bytes (testdata/bck201's M01 to M04).
//
// Writing, once a block has reached the reel's end-of-tape marker,
// BACKUP ends the volume (backup.Writer's carry, rms's EndVolume),
// unloads the reel, and asks for the next volume:
//
//	%BACKUP-I-RESUME, resuming operation on volume 2
//	%MOUNT-F-VOLINV, volume is not software enabled
//	%BACKUP-I-READYWRITE, mount volume 2 on _SIMVAX$MUA1: for writing
//	Enter "YES" when ready:
//
// With /ASSIST, the default, and an operator enabled for TAPES, the
// operators are asked instead, MOUNT's way (M04):
//
//	%MOUNT-I-OPRQST, Please mount volume AS0002 in device _SIMVAX$MUA1:
//	BACKUP requests: Saveset AS.BCK, Volume number 02, write ENABLED
//	%MOUNT-I-MOUNTED, AS0002 mounted on _SIMVAX$MUA1:
//	%MOUNT-I-RQSTDON, operator request canceled; mount completed successfully
//
// The operators are told "Request 2 was satisfied." when the reel is
// loaded. The next reel is checked as the first was (settleReel), its
// MOUNTERR naming its volume, and begun anew whatever /REWIND said; a
// reel begun anew after the first is DENSITY's warning, "MUA1:[]MV.BCK;
// does not support specified density - default used", before MOUNTED,
// as both of VMS's were, and its code the command's status, %X10A38280
// (why VMS warned is unconfirmed: the probe gave no /DENSITY).
//
// The next volume's label is /LABEL's next, else the first four
// characters of the last volume's label and the volume's number in two
// digits, MV0001's next MV0002, as the manual describes /LABEL (a label
// shorter than four characters is padded with underscores: unconfirmed).
//
// Reading, a save set whose section on the reel ends at EOV labels goes
// on on the next volume: what the reel held is used first (the listing's
// files, the files restored or compared whole), then the reel unloaded
// and the next asked for as above, READYREAD's "for reading", and
// mounted as the reel's own label. A listing then shows the volume's
// summary, "Save set: MV.BCK, volume 2", after a blank line.
//
// In a single-user system nothing else runs while BACKUP waits at its
// prompt, so the next reel can be loaded only by a reel loaded out of
// band (a script's ATTACH REEL); the prompt is asked all the same, as
// VMS's was. A drive with a stacker (docs/planning/PHASE-203 - tapes
// milestone.md, Decision 3) has loaded the next reel by the time BACKUP
// asks for it, so its mount succeeds and no prompt is needed, as with a
// DEC tape loader; the reel's label is checked as any other's.

// backupLabelMatches reports whether a reel labeled volume will do for
// BACKUP's label requested, by the manual's rules for /LABEL: both
// padded with blanks to six characters, their first four the same, or
// the reel's first four ending in underscores and the requested label
// what comes before them (ABN_ for ABN, not ABNE); then the fifth and
// sixth the same, except where the reel's is a digit (MARK12 for MARK).
// VMS 7.1's probe had no reel these rules tell from an exact match
// (unconfirmed beyond it).
func backupLabelMatches(volume, requested string) bool {
	v := fmt.Sprintf("%-6s", strings.ToUpper(volume))
	r := fmt.Sprintf("%-6s", strings.ToUpper(requested))

	if len(v) > 6 || len(r) > 6 {
		return v == r
	}

	if v[:4] != r[:4] {
		before := strings.TrimRight(v[:4], "_")
		if before == v[:4] || strings.TrimRight(r, " ") != before {
			return false
		}
	}

	for i := 4; i < 6; i++ {
		if v[i] != r[i] && (v[i] < '0' || v[i] > '9') {
			return false
		}
	}

	return true
}

// nextVolumeLabel is the label of a save set's volume, from 2: labels'
// entry for it (/LABEL's), else rms.NextVolumeLabel's from last, the
// volume before's label.
func nextVolumeLabel(labels []string, last string, volume int) string {
	if volume-1 < len(labels) {
		label := strings.ToUpper(strings.TrimSpace(labels[volume-1]))

		return label[:min(len(label), 6)]
	}

	return rms.NextVolumeLabel(last, volume)
}

// tapeSaveVolumes is a save to tape's output, a backup.VolumeOutput: the
// save set's blocks written on the reel as they're made, and at its end
// the volume ended and the next begun (NextVolume).
type tapeSaveVolumes struct {
	c   *Context
	cmd BackupCommand
	t   backupTape
	w   *rms.TapeSaveSetWriter

	// opts are the save's tape qualifiers, for each volume's labels.
	opts tapeSaveOptions

	// label is the volume's label, volume its number.
	label  string
	volume int

	// noted are the warnings the switches gave, for the command's status.
	noted []uint32

	// journal is /JOURNAL's journal, which records each volume; nil
	// without it.
	journal *backupJournal
}

// Write writes blocks on the reel.
func (v *tapeSaveVolumes) Write(blocks []byte) (int, error) { return v.w.Write(blocks) }

// AtEnd reports whether the reel is at its end-of-tape marker.
func (v *tapeSaveVolumes) AtEnd() bool { return v.w.AtEnd() }

// NextVolume ends the volume and begins the save set's next on the next
// reel (this file's comment): the volume's trailer labels written, the
// reel unloaded, the next asked for, mounted, checked, and begun.
func (v *tapeSaveVolumes) NextVolume() error {
	c, t := v.c, v.t

	if err := v.w.EndVolume(); err != nil {
		return c.tapeWriteFailure(t, err)
	}

	_ = c.dismountTape(t.drive, t.physical, false)

	v.volume++
	v.label = nextVolumeLabel(v.cmd.Output.Label, v.label, v.volume)

	if v.journal != nil {
		v.journal.w.NextVolume(v.label, v.volume)
	}

	c.Printf("%s\n", BackupLine(vmsdef.BackupResume, v.volume))

	if err := c.loadNextReel(v.cmd, t, v.label, v.volume, true); err != nil {
		return err
	}

	p := tapePlace{label: v.label, rewind: true, volume: v.volume}
	p.next = func() error { return c.loadNextReel(v.cmd, t, v.label, v.volume, true) }

	if err := c.settleReel(v.cmd, t, &p, false); err != nil {
		return err
	}

	v.noted = append(v.noted, vmsdef.BackupDensity)

	vol1, vol2 := v.opts.volumeLabels(v.label)

	if err := v.w.BeginVolume(vol1, vol2); err != nil {
		return c.tapeWriteFailure(t, err)
	}

	return nil
}

// densityName is t's save set as DENSITY names it, "MUA1:[]MV.BCK;".
func (t backupTape) densityName() string {
	return t.physical + ":[]" + t.name + ";"
}

// loadNextReel waits for the reel of the save set's volume in t's drive,
// labeled label for a write (else any, mounted as its own label): RESUME
// said, the drive just unloaded. A mount that finds the drive empty asks
// for the reel (this file's comment): the operators, with /ASSIST and
// one enabled for TAPES (requestReel); else VOLINV, READYWRITE or
// READYREAD, and the prompt, at which any answer tries the mount again
// (unconfirmed: VMS's prompt asked for YES, the only answer the probe
// gave). The terminal's end of file (Ctrl/Z), or no terminal to ask at,
// ends the command with ABORT (unconfirmed).
func (c *Context) loadNextReel(cmd BackupCommand, t backupTape, label string, volume int, write bool) error {
	mountAs, ready := label, vmsdef.BackupReadyWrite
	if !write {
		mountAs, ready = "", vmsdef.BackupReadyRead
	}

	for {
		err := c.mountForBackup(t, mountAs, label, nil)
		if err == nil || troubleOf(err) != troubleEmpty {
			return err
		}

		need := &corevms.VaultNeed{
			Kind: corevms.VaultBackupVolume, Device: t.physical, Label: label,
			Write: write, Create: write, SaveSet: t.name, Volume: volume,
		}

		// The vault serves the request when it can, whoever else is
		// there; else the operators answer it, or the user at the
		// prompt.
		if c.assistBackup(cmd) || !cmd.NoAssist && c.Wait != nil && c.RTL.VaultServes(need) {
			return c.requestReel(t, mountAs, label, volume, need)
		}

		c.Printf("%%%s\n", vmserrors.New(vmserrors.MOUNT_VOLINV))
		c.Printf("%s\n", BackupLine(ready, volume, c.driveName(t.physical)))

		if c.AskConfirm == nil {
			return backupMessage(vmsdef.BackupAbort)
		}

		if _, ok := c.AskConfirm(vmsdef.BackupReadyPrompt); !ok {
			return backupMessage(vmsdef.BackupAbort)
		}
	}
}

// requestReel asks the TAPES operators for the reel of the save set's
// volume labeled label, and waits, the other processes running, until
// the drive changes and the mount (as mountAs) is made: MOUNTED, then
// RQSTDON, the operators told the request was satisfied, as VMS 7.1's
// were (testdata/bck201's M04). A reply is shown, OPREPLY; REPLY/ABORT
// ends the command with ABORT, and another reply asks anew if the drive
// is still empty (unconfirmed, both, and the request's "write DISABLED"
// for a read). A Ctrl/Y gives the request up (errMountCanceled), and a
// forced exit ends BACKUP with the exit's status.
func (c *Context) requestReel(t backupTape, mountAs, label string, volume int, need *corevms.VaultNeed) error {
	access := "ENABLED"
	if !need.Write {
		access = "DISABLED"
	}

	lines := []string{
		fmt.Sprintf("Please mount volume %s in device %s", label, c.driveName(t.physical)),
		fmt.Sprintf("BACKUP requests: Saveset %s, Volume number %02d, write %s", t.name, volume%100, access),
	}

	for {
		request := c.RTL.TapeRequest(need, lines...)
		if request == nil {
			return backupMessage(vmsdef.BackupAbort)
		}

		c.Printf("%%%s\n", vmserrors.New(vmserrors.MOUNT_OPRQST, strings.Join(lines, "\n")))

		done, err := c.awaitReel(t, request, mountAs, label)
		if done {
			return err
		}
	}
}

// awaitReel waits out requestReel's request: done is false when an
// operator's reply ended it with the drive still empty, and it is to be
// made anew.
func (c *Context) awaitReel(t backupTape, request *corevms.OperatorRequest, mountAs, label string) (done bool, err error) {
	before := c.driveState(t.physical)

	for {
		ready := func() bool { return request.Answered() || c.driveState(t.physical) != before }

		if _, interrupted := c.Wait(ready, assistWait); interrupted {
			c.RTL.EndMountRequest(request, false)

			if c.ForcedExit != nil {
				if st, forced := c.ForcedExit(); forced {
					return true, c.forcedBackupEnd(st)
				}
			}

			return true, errMountCanceled
		}

		replied := false

		for _, ans := range request.TakeAnswers() {
			if ans.Kind == corevms.OperatorPending {
				continue
			}

			c.Printf("%s\n", BackupLine(vmsdef.BackupOpReply, ans.Reply))

			if ans.Kind == corevms.OperatorAbort {
				return true, backupMessage(vmsdef.BackupAbort)
			}

			replied = true
		}

		before = c.driveState(t.physical)

		err := c.mountForBackup(t, mountAs, label, nil)
		if err == nil {
			c.Printf("%%%s\n", vmserrors.New(vmserrors.MOUNT_RQSTDON))
			c.RTL.EndMountRequest(request, true)

			return true, nil
		}

		if troubleOf(err) != troubleEmpty {
			c.RTL.EndMountRequest(request, false)

			return true, err
		}

		if replied {
			return false, nil
		}
	}
}

// volumeLabels are the volume labels a save to tape begins a volume
// labeled label with: VOL1, and with /PROTECTION VOL1's protected form
// and a VOL2 with the owner and protection, as VMS 7.1 wrote PROT01
// (testdata/bck201's W05) and as INITIALIZE/PROTECTION writes one.
func (o tapeSaveOptions) volumeLabels(label string) (ansilabel.Volume1, *ansilabel.Volume2) {
	vol1 := ansilabel.Volume1{ID: label, Version: ansilabel.StandardVersion}
	if !o.protected {
		return vol1, nil
	}

	vol1.Accessibility = ansilabel.ProtectedAccessibility
	vol1.Implementation = ansilabel.Implementation
	vol1.Version = ansilabel.ProtectedVersion

	return vol1, &ansilabel.Volume2{Owner: o.volumeOwner, Protection: o.protection}
}

// readNextSection reads in's save set's next section, after the one
// whose HDR1 is last, sections what has been read: the reel unloaded,
// RESUME, the next asked for and mounted as its own label
// (loadNextReel), its first file the save set's next section, and in's
// Set made anew from every section. A reel that doesn't begin with that
// section is unloaded and the reel asked for again (unconfirmed: what
// VMS's BACKUP says of it).
func (c *Context) readNextSection(cmd BackupCommand, t backupTape, in *SaveSetInput, sections *[][]byte, last *ansilabel.Header1) error {
	label := ""
	if m, mounted := c.Mounts.TapeMounted(t.physical); mounted {
		label = m.Label
	}

	_ = c.dismountTape(t.drive, t.physical, false)

	in.volume++
	label = nextVolumeLabel(nil, label, in.volume)

	c.Printf("%s\n", BackupLine(vmsdef.BackupResume, in.volume))

	var read rms.TapeSaveSetRead

	for {
		if err := c.loadNextReel(cmd, t, label, in.volume, false); err != nil {
			return err
		}

		var err error

		read, err = c.Mounts.ReadTapeSaveSetSection(t.physical, *last)
		if err == nil {
			break
		}

		if !errors.Is(err, rms.ErrTapeWrongSection) {
			return err
		}

		_ = c.dismountTape(t.drive, t.physical, false)
	}

	*sections = append(*sections, read.Blocks)
	*last = read.Header

	set, err := backup.ReadVolumes(*sections, backup.Options{CheckCRC: cmd.CheckCRC})
	if err != nil {
		return err
	}

	in.Set = set

	if !read.Continues {
		in.next = nil
	}

	return nil
}

// walkFiles calls visit with each of in's files in order. A save set on
// several reels is walked a volume at a time: the files what has been
// read holds, those not yet whole held back when whole says a file is
// used whole (a restore, a compare; a listing needs only a file's
// attributes); then between, if set, before the next volume is asked
// for (next), and after, if set, once it is read, with its number; and
// so on to the last volume. The next volume's failure ends the walk.
func (in *SaveSetInput) walkFiles(whole bool, visit func(*backup.File), between func(), after func(volume int)) error {
	done := 0

	for {
		files := in.Set.Files
		upto := len(files)

		if in.next != nil && whole && upto > done && len(files[upto-1].Missing()) > 0 {
			upto--
		}

		for _, f := range files[done:upto] {
			visit(f)
		}

		done = upto

		if in.next == nil {
			return nil
		}

		if between != nil {
			between()
		}

		if err := in.next(); err != nil {
			return err
		}

		if after != nil {
			after(in.volume)
		}
	}
}
