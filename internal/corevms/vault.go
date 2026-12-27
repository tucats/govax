package corevms

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/vault"
)

// The vault: govax's automated operator for tapes (docs/planning/
// PHASE-204 - tape vault.md).
//
// A vault is a host directory of reels and disks, one subdirectory for
// each user (internal/vault). When a process asks for a volume, by an
// operator request that carries a need or by a tape mount's silent wait
// (vaultneed.go), the vault looks for the user's container of that
// label. After a moment (vax.vault.delay, on the system's clock), it
// loads the container into the drive, as SYSMAN's CONTAINER ATTACH
// would, or creates a new reel when the requester is writing one, and
// answers as an operator would:
//
//   - MOUNT's request: REPLY/TO with no text.
//   - BACKUP's request for its next reel: REPLY/TO with the label, which
//     BACKUP shows ("operator reply is "W52F02"").
//   - A volume set's request: REPLY/TO with the label, or, for a new
//     reel, REPLY/BLANK_TAPE with the label, which the tape ACP
//     initializes.
//   - A silent wait: nothing; the change in the drive wakes it.
//
// Its answers come from the operator _NODE$VAULT:, and it tells the
// operators what it did in a message from user VAULT, so OPERATOR.LOG
// records both.
//
// When it can't serve a request (no such reel, a label it doesn't
// serve, a drive holding someone else's reel, the user's limit), it
// tells the operators why. With a person who could answer (vaultPerson)
// and vax.vault.fallback "operator", the request is left to them;
// otherwise the vault aborts the request, or gives a silent wait up,
// so that a batch job ends rather than waiting for no one.
//
// A reel the vault loads for a request is held for the requester (a
// vaultHold) until a volume is mounted from it, the requesting process
// ends, or its time passes (VaultConfig's Hold, a minute by default). Between the vault's answer and the
// requester's mount, the reel is idle in the drive. Another user's
// request for the drive waits for the hold to end rather than taking
// the reel out from under the first, and another user's mount waiting
// for the drive doesn't wake for it (VaultHeldForAnother; SECURITY.md's
// S4-2).
//
// The vault does its work between processes' turns (pollEvents), on the
// machine; what it loads, it loads through the console's VaultLoader,
// the one place that decides attaches.

// VaultDriveState is what a drive holds, as the vault sees it.
type VaultDriveState int

// The drive states the vault tells apart.
const (
	// VaultDriveEmpty: nothing is in the drive.
	VaultDriveEmpty VaultDriveState = iota

	// VaultDriveIdle: a container the vault loaded, no volume mounted
	// from it now, one mounted earlier; the vault may take it out to
	// load another.
	VaultDriveIdle

	// VaultDriveBusy: a container the vault didn't load, which the vault
	// leaves alone.
	VaultDriveBusy

	// VaultDriveFresh: a container the vault loaded, no volume mounted
	// from it yet. The vault takes it out only for the process it was
	// loaded for, or once its hold has ended (vaultHold).
	VaultDriveFresh

	// VaultDriveMounted: a container the vault loaded, a volume mounted
	// from it, which the vault leaves alone.
	VaultDriveMounted
)

// VaultLoader loads drives for the vault: the console's, over dclcmd's
// vault.go. Each call runs on the machine.
type VaultLoader interface {
	// DriveState is what device's drive holds.
	DriveState(device string) VaultDriveState

	// Load puts the container at path, a reel or (disk) a disk, in
	// device's drive, taking out an idle or fresh container the vault
	// loaded first. capacity is a reel's capacity, as CreateReel's: the vault
	// loads each of its reels with the capacity it creates them with, so
	// that a reel's end of tape is where it was when it was written.
	Load(device, path string, disk bool, capacity int64) error

	// CreateReel creates the reel at path, which doesn't exist, puts it
	// in device's drive, and, with initialize, initializes it with
	// label, as INITIALIZE does. capacity is its capacity, as
	// rms.AttachOptions takes it (0 for the default). A reel that can't
	// be made whole is taken out and deleted again.
	CreateReel(device, path, label string, capacity int64, initialize bool) error
}

// vaultOperatorDevice is the device part of the name the vault answers
// requests under, "_NODE$VAULT:".
const vaultOperatorDevice = "VAULT"

// vaultUser is the user the vault's messages come from.
const vaultUser = "VAULT"

// vaultState is what the vault has seen: each request and silent wait
// it is serving or has served, by the request or the wait, with when it
// first saw it. A request or a wait it has finished with stays until it
// ends, so that the vault acts on each once.
type vaultState struct {
	seen map[any]*vaultSeen

	// held are the reels the vault loaded and holds for their
	// requesters, by drive.
	held map[string]*vaultHold
}

// vaultSeen is one request or wait the vault has seen.
type vaultSeen struct {
	at   uint64 // when, on the system's clock
	done bool   // the vault has acted on it

	// waiting is set while the request or wait is put off for another
	// process's hold on its drive, until is when that hold runs out.
	waiting bool
	until   uint64
}

// vaultHold is a container the vault loaded for a process's request,
// held for that process until a volume is mounted from it (the drive no
// longer VaultDriveFresh), the process ends, or until passes.
type vaultHold struct {
	device string       // the drive, as the loader takes it
	env    *Environment // the process it was loaded for
	pid    uint32       // its PID, which a later process doesn't share
	until  uint64       // when the hold runs out, on the system's clock
}

// vaultHoldTime is how long the vault holds a reel it loaded for its
// requester at most (VaultConfig's Hold), in the system clock's units,
// 100 nanoseconds.
func (sys *System) vaultHoldTime() uint64 {
	hold := sys.VaultConfig.Hold
	if hold <= 0 {
		hold = DefaultVaultHold
	}

	return uint64(hold / (100 * time.Nanosecond))
}

// live reports whether h still holds its drive: the container is fresh,
// the process it was loaded for is there, and its time hasn't run out.
func (h *vaultHold) live(sys *System, now uint64) bool {
	if now >= h.until || sys.VaultLoader.DriveState(h.device) != VaultDriveFresh {
		return false
	}

	env, ok := sys.FindProcess(h.pid)

	return ok && env == h.env
}

// vaultJob is one request or silent wait for the vault to serve: what
// it needs, the requesting process, and the request (nil for a wait) or
// the wait (nil for a request).
type vaultJob struct {
	need    VaultNeed
	env     *Environment
	request *operatorRequest
	wait    *VolumeWait
}

// VaultOn reports whether sys has a vault: a directory, and the
// console's loader.
func (sys *System) VaultOn() bool { return sys.VaultConfig.On() && sys.VaultLoader != nil }

// VaultServes reports whether the vault would act on a request with
// need: the vault is on, and the need names a label and a volume the
// vault holds kinds of. Where it does, a request is answerable even
// with no person at an operator terminal, so it is made and waited for
// (a single-user console's MOUNT, BACKUP, and volume sets).
func (env *Environment) VaultServes(need *VaultNeed) bool {
	return need != nil && need.Label != "" && env.System.VaultOn()
}

// vaultDelay is the vault's delay in the system clock's units, 100
// nanoseconds.
func (sys *System) vaultDelay() uint64 {
	return uint64(sys.VaultConfig.Delay / (100 * time.Nanosecond))
}

// pollVault is the vault's look at the requests and waits (pollEvents):
// each one with a need is seen, and served once the delay has passed
// since then.
func (sys *System) pollVault() {
	if !sys.VaultOn() {
		return
	}

	st := &sys.vault
	if st.seen == nil {
		st.seen = map[any]*vaultSeen{}
	}

	now := sys.now()
	live := map[any]bool{}

	type dueJob struct {
		job  vaultJob
		seen *vaultSeen
	}

	var due []dueJob

	look := func(key any, job vaultJob) {
		live[key] = true

		s := st.seen[key]
		if s == nil {
			s = &vaultSeen{at: now}
			st.seen[key] = s
		}

		if !s.done && now >= s.at+sys.vaultDelay() {
			due = append(due, dueJob{job: job, seen: s})
		}
	}

	if sys.Operator != nil {
		for _, r := range sys.Operator.requests {
			if r.need != nil && r.owner != nil {
				look(r, vaultJob{need: *r.need, env: r.owner, request: r})
			}
		}
	}

	for _, w := range sys.volumeWaits {
		look(w, vaultJob{need: w.need, env: w.env, wait: w})
	}

	for key := range st.seen {
		if !live[key] {
			delete(st.seen, key)
		}
	}

	for drive, h := range st.held {
		if !h.live(sys, now) {
			delete(st.held, drive)
		}
	}

	for _, d := range due {
		// A request for a drive another process's hold keeps waits,
		// looked at again each time, until the hold ends.
		if h := sys.vaultHolder(d.job); h != nil {
			d.seen.waiting, d.seen.until = true, h.until

			continue
		}

		d.seen.done, d.seen.waiting = true, false
		sys.vaultServe(d.job)
	}
}

// vaultHolder is the hold that keeps job's drive from it: another
// process's, still live; nil when there is none.
func (sys *System) vaultHolder(job vaultJob) *vaultHold {
	h := sys.vault.held[job.env.tapeDriveName(job.need.Device)]
	if h == nil || job.env.Process == nil || h.pid == job.env.Process.PID {
		return nil
	}

	return h
}

// VaultHeldForAnother reports whether the container in device's drive
// is one the vault loaded for another process's request and holds for
// it. A mount waiting for its volume in that drive doesn't take the
// change in the drive as its own (dclcmd's MountWait): it waits on,
// until the other process has mounted its volume or the hold has ended,
// rather than failing on the other's label or mounting the other's reel
// foreign.
func (env *Environment) VaultHeldForAnother(device string) bool {
	h := env.System.vault.held[env.tapeDriveName(device)]

	return h != nil && env.Process != nil && h.pid != env.Process.PID
}

// vaultHoldFor records that the vault loaded the container in drive's
// device for job's process, and holds it for that process.
func (sys *System) vaultHoldFor(job vaultJob, drive string) {
	if job.env.Process == nil {
		return
	}

	if sys.vault.held == nil {
		sys.vault.held = map[string]*vaultHold{}
	}

	sys.vault.held[drive] = &vaultHold{device: job.need.Device, env: job.env, pid: job.env.Process.PID,
		until: sys.now() + sys.vaultHoldTime()}
}

// nextVaultTime is when the vault next has something to do: the first
// time a request or wait it has seen comes due, for the idle machine's
// clock to move on to (nextTimer).
func (sys *System) nextVaultTime() (uint64, bool) {
	if !sys.VaultOn() {
		return 0, false
	}

	next, found := uint64(0), false

	for _, s := range sys.vault.seen {
		at := s.at + sys.vaultDelay()
		if s.waiting {
			// A wait for another's hold: the mount that ends it comes
			// with that process's turn; on an idle machine, the hold
			// runs out.
			at = max(at, s.until)
		}

		if !s.done && (!found || at < next) {
			next, found = at, true
		}
	}

	// A request or wait not yet seen is seen at the next look, and due
	// a delay after that.
	if !found && sys.vaultUnseen() {
		next, found = sys.now()+sys.vaultDelay(), true
	}

	return next, found
}

// vaultUnseen reports whether a request or wait with a need is there
// that the vault hasn't seen yet.
func (sys *System) vaultUnseen() bool {
	if sys.Operator != nil {
		for _, r := range sys.Operator.requests {
			if _, ok := sys.vault.seen[r]; r.need != nil && r.owner != nil && !ok {
				return true
			}
		}
	}

	for _, w := range sys.volumeWaits {
		if _, ok := sys.vault.seen[w]; !ok {
			return true
		}
	}

	return false
}

// vaultServe serves job: the container found, or created, and loaded,
// and the request answered; or, when that can't be done, the refusal
// (vaultRefuse).
func (sys *System) vaultServe(job vaultJob) {
	env, need := job.env, job.need
	cfg := sys.VaultConfig

	kind := vault.Reel
	if need.Disk {
		kind = vault.Disk
	}

	user := ""
	if env.Process != nil {
		user = env.Process.Username
	}

	drive := env.tapeDriveName(need.Device)

	if need.Label == "" {
		sys.vaultRefuse(job, "VAULT does not serve a request with no label")

		return
	}

	v := vault.New(cfg.Dir)

	path, found, err := v.Find(user, need.Label, kind)
	if err != nil {
		var nameErr *vault.NameError
		if errors.As(err, &nameErr) {
			sys.vaultRefuse(job, fmt.Sprintf("VAULT does not serve the %s %s", nameErr.What, nameErr.Name))
		} else {
			sys.vaultRefuse(job, fmt.Sprintf("VAULT cannot find %s %s of user %s", kind, need.Label, user))
		}

		return
	}

	switch sys.VaultLoader.DriveState(need.Device) {
	case VaultDriveBusy:
		sys.vaultRefuse(job, fmt.Sprintf("VAULT cannot load %s, which holds a volume the vault did not load", drive))

		return
	case VaultDriveMounted:
		sys.vaultRefuse(job, fmt.Sprintf("VAULT cannot load %s, where a volume is mounted", drive))

		return
	}

	created := false

	switch {
	case !found && (!need.Create || !cfg.Create || need.Disk):
		sys.vaultRefuse(job, fmt.Sprintf("VAULT has no %s %s for user %s", kind, need.Label, user))

		return
	case !found:
		if msg := sys.vaultCreate(job, v, user, path); msg != "" {
			sys.vaultRefuse(job, msg)

			return
		}

		created = true
	default:
		if msg := vaultGuard(need, path, user); msg != "" {
			sys.vaultRefuse(job, msg)

			return
		}

		if err := sys.VaultLoader.Load(need.Device, path, need.Disk, sys.VaultConfig.Capacity); err != nil {
			msg := fmt.Sprintf("VAULT cannot load %s %s of user %s", kind, need.Label, user)
			if errors.Is(err, hostlock.ErrLocked) {
				msg += ", in use by another govax session"
			}

			sys.vaultRefuse(job, msg)

			return
		}
	}

	sys.vaultHoldFor(job, drive)

	if need.Kind == VaultVolumeSet || need.Disk {
		env.UpdateTapeDevice(need.Device)
	}

	if created {
		sys.vaultNotice(env, job.classes(), fmt.Sprintf("VAULT created reel %s for user %s in %s", need.Label, user, drive))
	} else {
		sys.vaultNotice(env, job.classes(), fmt.Sprintf("VAULT loaded %s %s of user %s in %s", kind, need.Label, user, drive))
	}

	if job.request == nil {
		return
	}

	switch {
	case need.Kind == VaultMount:
		sys.vaultAnswer(job, OperatorComplete, "")
	case need.Kind == VaultVolumeSet && created:
		sys.vaultAnswer(job, OperatorBlank, need.Label)
	default:
		sys.vaultAnswer(job, OperatorComplete, need.Label)
	}
}

// vaultCreate creates user's reel at path for job and loads it: blank,
// for a volume set's request, which the tape ACP initializes when it is
// answered by REPLY/BLANK_TAPE; otherwise initialized with the label, as
// an operator's INITIALIZE would, so that BACKUP's label check passes.
// It returns the refusal's text, "" when the reel was made.
func (sys *System) vaultCreate(job vaultJob, v *vault.Vault, user, path string) string {
	cfg := sys.VaultConfig
	label := job.need.Label

	if err := v.Room(user, cfg.Limit); err != nil {
		if errors.Is(err, vault.ErrNoRoom) {
			return fmt.Sprintf("VAULT cannot create reel %s for user %s, which has reached the limit", label, user)
		}

		return fmt.Sprintf("VAULT cannot create reel %s for user %s", label, user)
	}

	if _, err := v.Prepare(user); err != nil {
		return fmt.Sprintf("VAULT cannot create reel %s for user %s", label, user)
	}

	initialize := job.need.Kind != VaultVolumeSet

	if err := sys.VaultLoader.CreateReel(job.need.Device, path, label, cfg.Capacity, initialize); err != nil {
		return fmt.Sprintf("VAULT cannot create reel %s for user %s", label, user)
	}

	return ""
}

// vaultGuard is the collision guard (Decision 9): for a save set's
// volume after the first, to be written, a reel whose first file is
// another save set is refused, its text returned; "" when the reel will
// do. BACKUP's next label is the first four characters of the last
// one's and the volume's number, so a daily DY1222's second volume is
// DY1202, December 2's reel, which BACKUP would begin anew if it had
// expired.
func vaultGuard(need VaultNeed, path, user string) string {
	if need.SaveSet == "" || need.Volume < 2 || !need.Write {
		return ""
	}

	info, err := vault.FirstFile(path)
	if err != nil || info.FirstFile == "" || strings.EqualFold(info.FirstFile, need.SaveSet) {
		return ""
	}

	return fmt.Sprintf("VAULT reel %s of user %s holds save set %s", need.Label, user, info.FirstFile)
}

// classes are the operator classes job's request is for, or, for a
// silent wait, the classes its request would have been for.
func (job vaultJob) classes() uint32 {
	switch {
	case job.request != nil:
		return job.request.classes
	case job.need.Disk:
		return containerClasses
	}

	return opcClassTapes
}

// vaultRefuse is the vault's refusal of job, text saying why: the
// operators told, and the request left to a person who could answer it
// (vaultPerson, unless vax.vault.fallback is "abort"); otherwise the
// request aborted with text as the reply, or the silent wait given up.
func (sys *System) vaultRefuse(job vaultJob, text string) {
	classes := job.classes()

	if !sys.VaultConfig.AbortAlways && sys.vaultPerson(classes, job.env) {
		sys.vaultNotice(job.env, classes, text)

		return
	}

	if job.request != nil {
		sys.vaultAnswer(job, OperatorAbort, text)

		return
	}

	sys.vaultNotice(job.env, classes, text)
	job.wait.GiveUp()
}

// vaultPerson reports whether a person could answer a request for the
// classes from env's process: an operator terminal enabled for them,
// someone logged in at it, and not the requester's own terminal, whose
// process is the one waiting. The console counts when someone is logged
// in there; an idle console doesn't.
func (sys *System) vaultPerson(classes uint32, env *Environment) bool {
	opr := sys.Operator
	if opr == nil {
		return false
	}

	answers := func(t *Terminal) bool {
		return t != nil && t != env.terminal && t.Attached(sys) != nil
	}

	if opr.console&classes != 0 && answers(sys.ConsoleTerminal()) {
		return true
	}

	for device, mask := range opr.units {
		if mask&classes != 0 && answers(sys.Terminal(device)) {
			return true
		}
	}

	return false
}

// vaultAnswer answers job's request as the vault, with text: the
// requester told, as REPLY's answers tell it, and the answer logged.
func (sys *System) vaultAnswer(job vaultJob, kind OperatorReplyKind, text string) {
	r := job.request
	if sys.findRequest(r.number) != r {
		return
	}

	status := opcRqstCmplte
	if kind == OperatorAbort {
		status = opcRqstAbort
	}

	job.env.answerRequestBy(r, kind, status, text, "_"+job.env.NodeName+"$"+vaultOperatorDevice+":")
}

// vaultNotice tells the operators enabled for the classes text, in a
// message from the vault: "Message from user VAULT on NODE", then text.
func (sys *System) vaultNotice(env *Environment, classes uint32, text string) {
	env.opcomSend(classes, nil, fmt.Sprintf("Message from user %s on %s", vaultUser, env.NodeName), text)
}
