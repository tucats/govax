package corevms

import "slices"

// What an operator request for a volume needs (docs/planning/PHASE-204 -
// tape vault.md, Decision 4). The code that asks the operators for a
// volume knows exactly what it wants, and says so beside the request's
// text, so that the vault reads the need, never the text. Who asks is
// the request's owner, the process that made it.
//
// Four kinds of request ask for a volume:
//
//   - MOUNT's operator-assisted mount (dclcmd's assist.go), BACKUP's
//     mount of a save set's first reel among them: "Please mount volume
//     LABEL in device _NODE$MUA0:", VaultMount. A change in the drive
//     satisfies it; REPLY/TO must have no text.
//   - BACKUP's request for a save set's next reel (dclcmd's
//     backupvolumes.go): VaultBackupVolume. A change in the drive
//     satisfies it; a reply's text is only shown.
//   - RMS's request for a volume of a tape set (tapevolume.go):
//     VaultVolumeSet. Only a reply answers it, REPLY/TO with the label,
//     or REPLY/BLANK_TAPE with the label for a new, blank reel.
//   - BACKUP's question about a reel it can't use (QUIT, NEW, or
//     OVERWRITE): no need. Answering it takes a person's judgment.

// VaultNeedKind is which of the requests for a volume a request is.
type VaultNeedKind int

// The requests for a volume that carry a need.
const (
	VaultMount VaultNeedKind = iota + 1
	VaultBackupVolume
	VaultVolumeSet
)

// VaultNeed is what an operator request for a volume needs.
type VaultNeed struct {
	Kind VaultNeedKind

	// Device is the drive's name as the mount table keys it ("MUA1");
	// Disk is set for a disk drive (MOUNT's only).
	Device string
	Disk   bool

	// Label is the volume's label, "" when the request names none (a
	// mount with /OVERRIDE=IDENTIFICATION, a set mounted with one label
	// read past its first volume).
	Label string

	// Write says the requester will write on the volume. Create says it
	// may be a new one: a save set written, or a tape set written past
	// its last volume. MOUNT never says either, since it doesn't know
	// what the requester will do.
	Write, Create bool

	// SaveSet is BACKUP's save set ("DY1222.BCK"), "" for the rest.
	SaveSet string

	// Volume is the save set's volume number (from 1), or the tape set's
	// relative volume.
	Volume int

	// Remount says a tape set's request is a REMOUNT, a volume before
	// the one in the drive.
	Remount bool
}

// OutstandingRequest is an operator request still waiting for an
// answer: its number, the lines the operators were shown, the classes
// it is for, its need when it asks for a volume (nil otherwise), and
// the username of the process that made it ("" for one with no owner).
type OutstandingRequest struct {
	Number  uint32
	Lines   []string
	Classes uint32
	Need    *VaultNeed
	User    string
}

// OutstandingRequests are the requests no operator has answered yet, in
// the order they were made.
func (sys *System) OutstandingRequests() []OutstandingRequest {
	if sys.Operator == nil {
		return nil
	}

	var out []OutstandingRequest

	for _, r := range sys.Operator.requests {
		o := OutstandingRequest{Number: r.number, Lines: slices.Clone(r.lines), Classes: r.classes}

		if r.need != nil {
			need := *r.need
			o.Need = &need
		}

		if r.owner != nil && r.owner.Process != nil {
			o.User = r.owner.Process.Username
		}

		out = append(out, o)
	}

	return out
}

// A tape's mount waits for its reel without a word to anyone, as VMS
// 7.1's MOUNT waited on simh (dclcmd's MountWait; testdata/drv198's
// Y02): no request is made, so the operators, the vault among them,
// see nothing. Such a wait says what it needs here instead (a
// VolumeWait), so that the vault can load the reel, or give the wait
// up when it can't and no person is there to help.

// VolumeWait is a process's silent wait for a volume in a drive.
type VolumeWait struct {
	env  *Environment
	need VaultNeed

	// givenUp is set when the vault gave the wait up (GiveUp); the mount
	// then fails as it would have without waiting.
	givenUp bool
}

// WaitForVolume says that env's process waits, silently, for the volume
// need asks for: the wait is the vault's to serve until End.
func (env *Environment) WaitForVolume(need VaultNeed) *VolumeWait {
	w := &VolumeWait{env: env, need: need}
	env.System.volumeWaits = append(env.System.volumeWaits, w)

	return w
}

// End ends w: the mount was made, failed, or was given up. It may be
// called more than once, and on a nil w.
func (w *VolumeWait) End() {
	if w == nil {
		return
	}

	sys := w.env.System
	sys.volumeWaits = slices.DeleteFunc(sys.volumeWaits, func(x *VolumeWait) bool { return x == w })
}

// GivenUp reports whether the vault gave w up: the mount is to fail.
func (w *VolumeWait) GivenUp() bool { return w != nil && w.givenUp }

// GiveUp gives w up: the waiting mount fails at its next look.
func (w *VolumeWait) GiveUp() { w.givenUp = true }

// Need is what w waits for.
func (w *VolumeWait) Need() VaultNeed { return w.need }

// User is the username of w's process.
func (w *VolumeWait) User() string {
	if w.env.Process == nil {
		return ""
	}

	return w.env.Process.Username
}

// VolumeWaits are the silent waits for volumes under way, in the order
// they began.
func (sys *System) VolumeWaits() []*VolumeWait { return slices.Clone(sys.volumeWaits) }

// endVolumeWaits ends env's process's silent waits, as its deletion
// ends them.
func (env *Environment) endVolumeWaits() {
	sys := env.System
	sys.volumeWaits = slices.DeleteFunc(sys.volumeWaits, func(x *VolumeWait) bool { return x.env == env })
}
