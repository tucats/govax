package console

import (
	"errors"
	"io"
	"strings"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmserrors"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/vmsdef"
)

// volumeServices is the mount engine as $MOUNT and $DISMOU call it
// (corevms.VolumeServices; docs/planning/PHASE-193 - mount services.md,
// Decision 2): dclcmd's MountVolume and DismountVolume, run on a context
// made from the calling process rather than from the DCL running at the
// console.
type volumeServices struct{ c *Console }

// context is the engine's context for env's process: its logical names,
// its RMS session, and its SYS$OUTPUT, with the machine's tables. It has
// no terminal to ask at and no $STATUS to set: a service only returns
// its condition value.
func (v volumeServices) context(env *corevms.Environment) *dclcmd.Context {
	m := v.c.Machine

	return &dclcmd.Context{
		Out:              processOutput{env},
		ContainerSession: env.Session,
		Logicals:         env.Logicals,
		RTL:              env,
		Mounts:           m.Mounts,
		Devices:          m.Devices,
		Paths:            m.Paths,
		HostLibrary:      v.c.HostLibrary,
		HostRoot:         m.HostRoot,
		ShimLinks:        machine.ShimTable,
		Service:          true,
		Verbose:          true,
	}
}

// NeedsLabel is the engine's MountNeedsLabel for env's process.
func (v volumeServices) NeedsLabel(env *corevms.Environment, device string) bool {
	return v.context(env).MountNeedsLabel(device)
}

// TapeDrive is the engine's MountsTape for env's process.
func (v volumeServices) TapeDrive(env *corevms.Environment, device string) bool {
	return v.context(env).MountsTape(device)
}

// Mount is $MOUNT of items. Without MNT$M_MESSAGE the service writes
// nothing (testdata/mnt193's E cases), so the engine's output goes
// nowhere; with it, the engine writes what MOUNT writes (MOUNTED,
// WRITELOCK, QUOTAFNF, an assisted mount's OPRQST and the rest) and a
// failure's message is written here, its status returned with the
// inhibit bit set, as VMS 7.1's was. An assisted mount's wait is
// returned as a MountPending.
func (v volumeServices) Mount(env *corevms.Environment, items corevms.MountItems) (uint32, corevms.MountPending) {
	r := mountResult{env: env, message: items.Flags&vmsdef.ProbedDefinitions["MNT$M_MESSAGE"] != 0}

	ctx := v.context(env)
	if !r.message {
		ctx.Out = io.Discard
	}

	err := ctx.MountVolume(mountRequest(items))

	var wait *dclcmd.MountWait
	if errors.As(err, &wait) {
		return 0, pendingMount{wait: wait, result: r}
	}

	return r.status(err), nil
}

// mountResult turns the engine's result into $MOUNT's condition value
// for env's process.
type mountResult struct {
	env     *corevms.Environment
	message bool
}

// status is err's condition value: SS$_NORMAL for none; else, with
// MNT$M_MESSAGE, its message written and the inhibit bit set, and
// without, the value alone.
func (r mountResult) status(err error) uint32 {
	if err == nil {
		return ssNormal
	}

	status := dclshell.ConditionValue(err) &^ stsInhibitMsg
	if !r.message {
		return status
	}

	_, _ = processOutput{r.env}.Write([]byte("%" + err.Error() + "\n"))

	return status | stsInhibitMsg
}

// pendingMount is a MountWait as corevms.MountPending.
type pendingMount struct {
	wait   *dclcmd.MountWait
	result mountResult
}

func (p pendingMount) Ready() bool { return p.wait.Ready() }

func (p pendingMount) Next() (uint32, bool) {
	done, err := p.wait.Next()
	if !done {
		return 0, false
	}

	return p.result.status(err), true
}

func (p pendingMount) Cancel() { p.wait.Cancel() }

// Dismount is $DISMOU of device with flags (docs/planning/PHASE-193 -
// mount services.md, Decision 8): DMT$M_ABORT, NOUNLOAD, and OVR_CHECKS
// carried out; UNLOAD, UNIT, and CLUSTER change nothing, and a bit VMS
// 7.1 doesn't define is ignored (unconfirmed). The service writes its
// DISM messages always, and returns the status of a refusal it wrote
// inhibited (USERFILES, MARKEDDMT); any other condition, a system
// service's (NOSUCHDEV, DEVALLOC, NOSYSNAM, ...), is returned as it is,
// for its caller to show.
func (v volumeServices) Dismount(env *corevms.Environment, device string, flags uint32) uint32 {
	flag := func(name string) bool { return flags&vmsdef.ProbedDefinitions["DMT$M_"+name] != 0 }

	err := v.context(env).DismountVolume(device, flag("ABORT"), flag("NOUNLOAD"), flag("OVR_CHECKS"))
	if err == nil {
		return ssNormal
	}

	status := dclshell.ConditionValue(err)
	if !vmserrors.MessageInhibited(err) {
		status &^= stsInhibitMsg
	}

	return status
}

// mountRequest is the MOUNT request items stand for: the first device
// and label, and the qualifiers the flags are.
func mountRequest(items corevms.MountItems) dclcmd.MountRequest {
	flag := func(name string) bool { return items.Flags&vmsdef.ProbedDefinitions["MNT$M_"+name] != 0 }
	flag2 := func(name string) bool { return items.Flags2&vmsdef.ProbedDefinitions["MNT2$M_"+name] != 0 }

	req := dclcmd.MountRequest{
		LogicalName: items.LogicalName,
		Qualifiers: dclcmd.MountQualifiers{
			Write:     !flag("NOWRITE"),
			Log:       flag("MESSAGE"),
			System:    flag("SYSTEM"),
			Group:     flag("GROUP"),
			Share:     flag("SHARE"),
			NoShare:   !flag("SYSTEM") && !flag("GROUP") && !flag("SHARE"),
			Quota:     flag2("DISKQ"),
			NoQuota:   flag("NODISKQ"),
			Assist:    !flag("NOASSIST"),
			Message:   flag("MESSAGE"),
			Comment:   items.Comment,
			Container: items.Container,
			Foreign:   flag("FOREIGN"),
			NoUnload:  flag("NOUNLOAD"),
			BlockSize: items.BlockSize,
			Density:   items.Density,

			HasDensity: items.HasDensity,
			RecordSize: items.RecordSize,
			NoHDR3:     flag("NOHDR3"),
		},
	}

	if len(items.Devices) > 0 {
		req.Device = items.Devices[0]
	}

	if len(items.Labels) > 0 {
		req.Label = items.Labels[0]
	}

	// A tape volume set's labels, and /INITIALIZE=CONTINUATION
	// (docs/planning/PHASE-200 - RMS and DCL on tape.md, subtask 9b).
	if len(items.Labels) > 1 {
		req.Qualifiers.Labels = items.Labels
	}

	req.Qualifiers.InitializeContinuation = flag("INIT_CONT")

	// The overrides, by /OVERRIDE's keywords.
	for _, o := range []struct{ flag, keyword string }{
		{"OVR_IDENT", "IDENTIFICATION"},
		{"OVR_LOCK", "LOCK"},
		{"OVR_ACCESS", "ACCESSIBILITY"},
		{"OVR_EXP", "EXPIRATION"},
		{"OVR_VOLO", "OWNER_IDENTIFIER"},
		{"OVR_SETID", "SETID"},
	} {
		if flag(o.flag) {
			req.Qualifiers.Override = append(req.Qualifiers.Override, o.keyword)
		}
	}

	q := &req.Qualifiers
	q.Owner, q.HasOwner = security.UIC(items.Owner), items.HasOwner
	q.Protection, q.HasProtection = items.Protection, items.HasProtection

	for _, code := range items.Items {
		switch code {
		case mountItem("PROCESSOR"):
			q.Processor = true
		case mountItem("WINDOW"), mountItem("EXTENT"), mountItem("FILEID"), mountItem("QUOTA"):
			q.OperItems = true
		}
	}

	return req
}

// mountItem is the value of $MNTDEF's MNT$_name.
func mountItem(name string) uint16 { return uint16(vmsdef.ProbedDefinitions["MNT$_"+name]) }

// serviceStatus is the condition value a service returns for err, the
// engine's result: SS$_NORMAL for none, and otherwise err's value with no
// inhibit bit, since nothing has shown its message.
func serviceStatus(err error) uint32 {
	if err == nil {
		return ssNormal
	}

	return dclshell.ConditionValue(err) &^ stsInhibitMsg
}

// processOutput writes to a process's SYS$OUTPUT a record a line, as a
// service's messages are written: an empty line is an empty record, as
// the blank line after an operator's reply is (testdata/mnt191's H01).
type processOutput struct{ env *corevms.Environment }

func (o processOutput) Write(p []byte) (int, error) {
	for _, line := range strings.SplitAfter(string(p), "\n") {
		if line == "" {
			continue // after the last newline
		}

		if _, err := o.env.PutOutput(strings.TrimSuffix(line, "\n")); err != nil {
			return 0, err
		}
	}

	return len(p), nil
}

// hostReels loads and unloads the tape and disk drives for the host, out of band
// (corevms.HostReels): a terminal script's ATTACH REEL and DETACH REEL
// (docs/planning/PHASE-198 - magtape driver.md, Decision 9), run on the
// machine. An attach is the command line's (--attach, AttachStanding):
// nothing checked but the drive and the file, no operator told, as an
// operator loads a drive by hand.
type hostReels struct{ c *Console }

// AttachReel puts the reel file in device's drive.
func (h hostReels) AttachReel(device, file string, writeLocked bool, capacity string) error {
	cmd := h.c.cmd()

	return cmd.AttachReel(cmd.ResolveUnit(device), file, writeLocked, capacity)
}

// DetachReel takes the reel out of device's drive.
func (h hostReels) DetachReel(device string) error {
	cmd := h.c.cmd()

	return cmd.DetachReel(cmd.ResolveUnit(device))
}

// AttachDisk puts the container file in device's disk drive.
func (h hostReels) AttachDisk(device, file string, writeLocked bool) error {
	cmd := h.c.cmd()

	return cmd.AttachDisk(cmd.ResolveUnit(device), file, writeLocked)
}

// DetachDisk takes the container out of device's disk drive.
func (h hostReels) DetachDisk(device string) error {
	cmd := h.c.cmd()

	return cmd.DetachDisk(cmd.ResolveUnit(device))
}

// vaultLoader loads drives for the vault (corevms.VaultLoader;
// docs/planning/PHASE-204 - tape vault.md), run on the machine, through
// dclcmd's vault.go: trusted attaches, as the command line's are, each
// marked as the vault's.
type vaultLoader struct{ c *Console }

// DriveState is what device's drive holds.
func (v vaultLoader) DriveState(device string) corevms.VaultDriveState {
	return v.c.cmd().VaultDriveState(device)
}

// Load puts the container at path in device's drive.
func (v vaultLoader) Load(device, path string, disk bool, capacity int64) error {
	return v.c.cmd().VaultLoad(device, path, disk, capacity)
}

// CreateReel creates the reel at path in device's drive.
func (v vaultLoader) CreateReel(device, path, label string, capacity int64, initialize bool) error {
	return v.c.cmd().VaultCreateReel(device, path, label, capacity, initialize)
}
