package dclcmd

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// The operator-assisted mount (docs/planning/PHASE-191 - containers and
// devices.md, Decision 5), VMS's /ASSIST, the default. A mount that fails
// for want of the volume (an empty drive, the wrong volume, a drive
// another job has) asks the DISKS and DEVICES operators for it through
// OPCOM, and waits, the other processes running, until an operator
// answers or the drive changes (an attach, a detach, a dismount). VMS 7.1
// did this (testdata/mnt191's F01 to P01):
//
//	$ MOUNT DUA3: SCR191 /COMMENT="h01 comment"
//	%MOUNT-I-OPRQST, Please mount volume SCR191 in device _SIMVAX$DUA3:
//	h01 comment
//	%MOUNT-I-OPREPLY, h01 aborted
//	10:55:48.76, request 4 was aborted by operator _SIMVAX$OPA0:
//
//	%MOUNT-F-OPRABORT, mount aborted by operator
//
// The operators are asked "Please mount volume LABEL in device
// _NODE$DUA3:" for an empty drive or the wrong volume (told first, in a
// message, that the drive "contains the wrong volume"), and "device
// _NODE$DUA2: is not available for mounting." for another job's. The
// answers:
//
//   - REPLY/ABORT ends the mount, OPRABORT.
//   - REPLY/PENDING is shown, and the mount waits on.
//   - REPLY/TO with no text is shown, and the mount tried again: still
//     failing, it asks anew.
//   - REPLY/TO "SUBSTITUTE dev" (or any abbreviation of SUBSTITUTE, "s
//     dua2") tries the mount on dev instead.
//   - REPLY/TO with any other text is a reply MOUNT can't use: the
//     operators are told "error in operator reply", the requester is
//     shown it and BADREPLY, and the mount asks anew.
//
// A change in the drive tries the mount again: done, MOUNT says MOUNTED
// and RQSTDON, and the operators are told the request "was satisfied".
// Ctrl/Y, then EXIT (or any command but CONTINUE), gives the request up,
// OPRQSTCAN, and leaves $STATUS as it was. A forced exit, a batch job's
// STOP/QUEUE/ENTRY, gives it up with the exit's status (forced).
//
// With no operator enabled for DISKS or DEVICES, MOUNT says NOOPR and
// waits for the drive to change; in a batch job (any process not
// interactive) it fails with BATCHNOOPR. In a single-user system the
// console's own request could never be answered, nothing else running
// while it waits, so MOUNT says OPRQST and NOOPR and fails as /NOASSIST
// would (Question 4; DEVIATIONS.md). /NOMESSAGE keeps every message but
// the failure from the requester.

// errMountCanceled is an operator-assisted mount a Ctrl/Y ended:
// MountCommand ends with no message, $STATUS left as it was.
var errMountCanceled = errors.New("the operator-assisted mount was canceled")

// assistWait is how long one wait of an assisted mount lasts before it
// waits again: it has no end of its own.
const assistWait = time.Hour

// mountTrouble is why a drive's volume can't be mounted, when an
// operator could put it right.
type mountTrouble int

const (
	troubleNone        mountTrouble = iota
	troubleEmpty                    // the drive holds nothing (MEDOFL)
	troubleWrongVolume              // another volume is in it (INCVOLLABEL)
	troubleUnavailable              // another job has it (DEVALLOC)
)

// troubleOf is err's mountTrouble: troubleNone for a failure no operator
// can help.
func troubleOf(err error) mountTrouble {
	var cond vmserrors.ConditionError
	if !errors.As(err, &cond) {
		return troubleNone
	}

	switch cond.Status &^ stsInhibitMsg {
	case vmserrors.MOUNT_MEDOFL:
		return troubleEmpty
	case vmserrors.MOUNT_INCVOLLABEL:
		return troubleWrongVolume
	case vmserrors.MOUNT_DEVALLOC:
		return troubleUnavailable
	}

	return troubleNone
}

// assistance is one operator-assisted mount's state: what it last asked
// for (the drive and its trouble), and the request outstanding, if any.
type assistance struct {
	c *Context
	q MountQualifiers

	// label is the volume asked for.
	label string

	// device and trouble are what was last asked for; asked is false
	// before the first request, and after an answer that ends one.
	device  string
	trouble mountTrouble
	asked   bool

	// request is the request outstanding; nil with no operator enabled.
	request *corevms.OperatorRequest
}

// assistedMount is a mount that failed with failure, helped by the
// operators (see above). physical, label, logical, anyLabel, q, and kind
// are the mount's (mountFromDrive).
func (c *Context) assistedMount(physical, label, logical string, anyLabel bool, q MountQualifiers, kind rms.MountKind, failure error) error {
	if c.RTL == nil || c.Wait == nil || troubleOf(failure) == troubleNone {
		return failure
	}

	a := &assistance{c: c, q: q, label: label}

	for {
		trouble := troubleOf(failure)
		if trouble == troubleNone {
			a.end(false)

			return failure
		}

		if !a.asked || a.device != physical || a.trouble != trouble {
			a.end(false)

			if err := a.ask(physical, trouble, failure); err != nil {
				return err
			}
		}

		before := c.driveState(physical)

		waited, interrupted := c.Wait(func() bool {
			return (a.request != nil && a.request.Answered()) || c.driveState(physical) != before
		}, assistWait)

		switch {
		case interrupted && c.ForcedExit != nil:
			if st, forced := c.ForcedExit(); forced {
				return a.forced(st)
			}

			fallthrough
		case interrupted:
			if a.request != nil {
				a.say(vmserrors.MOUNT_OPRQSTCAN)
			}

			a.end(false)

			return errMountCanceled
		case !waited:
			a.end(false)

			return failure
		}

		next, err := a.takeAnswers(physical)
		if err != nil {
			return err
		}

		physical = next

		if failure = c.mountDrive(physical, label, logical, anyLabel, q, kind); failure == nil {
			if a.request != nil {
				a.say(vmserrors.MOUNT_RQSTDON)
				a.end(true)
			}

			return nil
		}
	}
}

// forced ends an assisted mount a forced exit ended, as the exit ends
// MOUNT's image on VMS: the exit's status is shown, then OPRQSTCAN if the
// operators were asked, and the mount fails with the status, its message
// shown and $STATUS the status itself, without STS$M_INHIB_MSG. VMS
// 7.1's batch job, stopped by STOP/QUEUE/ENTRY, said "%JBC-F-JOBABORT,
// job aborted during execution" and OPRQSTCAN, and $STATUS was
// %X00048084 (testdata/mnt191's H02 and H07).
func (a *assistance) forced(status uint32) error {
	text := strings.TrimPrefix(ConditionLine(status), "-")
	a.c.Printf("%%%s\n", text)

	if a.request != nil {
		a.say(vmserrors.MOUNT_OPRQSTCAN)
	}

	a.end(false)
	a.c.setStatus(status)

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: status, Text: text})
}

// ask tells the operators what the mount on device needs, and the
// requester what was asked (OPRQST), the request's lines; or, with no
// operator, NOOPR, or a batch job's BATCHNOOPR. In a single-user system
// an interactive process's mount fails then with failure.
func (a *assistance) ask(device string, trouble mountTrouble, failure error) error {
	c := a.c
	name := c.driveName(device)

	a.device, a.trouble, a.asked = device, trouble, true

	text := fmt.Sprintf("Please mount volume %s in device %s", a.label, name)

	switch trouble {
	case troubleWrongVolume:
		notice := fmt.Sprintf("device %s contains the wrong volume", name)

		if c.RTL.Multiuser() || !c.interactive() {
			c.RTL.MountNotice(notice)
		}

		a.say(vmserrors.MOUNT_OPRQST, notice)
	case troubleUnavailable:
		text = fmt.Sprintf("device %s is not available for mounting.", name)
	}

	if a.label == "" && trouble != troubleUnavailable {
		// /OVERRIDE=IDENTIFICATION's mount asks for no label in
		// particular (unconfirmed: VMS's words).
		text = fmt.Sprintf("Please mount a volume in device %s", name)
	}

	lines := []string{text}
	if a.q.Comment != "" {
		lines = append(lines, a.q.Comment)
	}

	switch {
	case !c.RTL.Multiuser() && c.interactive():
		a.say(vmserrors.MOUNT_OPRQST, strings.Join(lines, "\n"))
		a.say(vmserrors.MOUNT_NOOPR)

		return failure
	case !c.RTL.MountRequestCovered():
		a.say(vmserrors.MOUNT_OPRQST, strings.Join(lines, "\n"))

		if !c.interactive() {
			return mountFailure(vmserrors.MOUNT_BATCHNOOPR)
		}

		a.say(vmserrors.MOUNT_NOOPR)

		return nil
	}

	a.request = c.RTL.MountRequest(lines...)
	a.say(vmserrors.MOUNT_OPRQST, strings.Join(lines, "\n"))

	return nil
}

// takeAnswers acts on the operators' answers to the request, if any:
// each shown (OPREPLY); /ABORT's ends the mount, OPRABORT; /PENDING's
// keeps the request; /TO's ends it, the mount tried again, on the device
// SUBSTITUTE names, or on device. It returns the device to try.
func (a *assistance) takeAnswers(device string) (string, error) {
	if a.request == nil {
		return device, nil
	}

	c := a.c

	for _, ans := range a.request.TakeAnswers() {
		a.say(vmserrors.MOUNT_OPREPLY, ans.Reply+"\n"+ans.Line+"\n")

		switch ans.Kind {
		case corevms.OperatorPending:
			continue
		case corevms.OperatorAbort:
			a.request, a.asked = nil, false

			if !a.q.Message {
				return "", vmserrors.ConditionError{Status: vmserrors.MOUNT_OPRABORT, Text: vmserrors.New(vmserrors.MOUNT_OPRABORT).Error()}
			}

			return "", mountFailure(vmserrors.MOUNT_OPRABORT)
		}

		a.request, a.asked = nil, false

		reply := strings.TrimSpace(ans.Reply)
		if reply == "" {
			continue
		}

		if dev, ok := c.substitute(reply); ok {
			device = dev

			continue
		}

		a.say(vmserrors.MOUNT_OPRQST, c.RTL.MountReplyError(reply, ans.Line)+"\n")
		a.say(vmserrors.MOUNT_BADREPLY)
	}

	return device, nil
}

// substitute reads reply as SUBSTITUTE's answer, "SUBSTITUTE dev" or any
// abbreviation of the word ("s dua2"), in either case: the device it
// names, translated, when it names a disk drive.
func (c *Context) substitute(reply string) (string, bool) {
	word, rest, ok := strings.Cut(reply, " ")
	if !ok || !strings.HasPrefix("SUBSTITUTE", strings.ToUpper(word)) {
		return "", false
	}

	physical, err := c.mountDevice(c.ResolveUnit(strings.TrimSpace(rest)))
	if err != nil || !deviceNameValid(physical) {
		return "", false
	}

	if _, ram := RAMDiskName(physical); ram {
		return "", false
	}

	return physical, true
}

// end ends the request outstanding, if any, the operators told it was
// satisfied (the mount made) or canceled.
func (a *assistance) end(satisfied bool) {
	if a.request != nil {
		a.c.RTL.EndMountRequest(a.request, satisfied)
		a.request = nil
	}
}

// say shows the requester one of the assisted mount's messages, unless
// /NOMESSAGE.
func (a *assistance) say(status uint32, args ...any) {
	if a.q.Message {
		a.c.Printf("%%%s\n", vmserrors.New(status, args...))
	}
}

// interactive reports whether the process is an interactive one, whose
// MOUNT may wait for an operator who isn't there yet (NOOPR) rather than
// fail (BATCHNOOPR).
func (c *Context) interactive() bool {
	return c.RTL.JobModeName() == "INTERACTIVE"
}

// driveName is physical's full name, "_NODE$DUA3:", as MOUNT names it
// to the operators and in its MOUNTED message; "_DUA3:" with no node or
// no process (before INITIALIZE/MEMORY).
func (c *Context) driveName(physical string) string {
	if c.RTL == nil {
		return "_" + physical + ":"
	}

	if node := c.RTL.NodeName; node != "" {
		return "_" + strings.ToUpper(node) + "$" + physical + ":"
	}

	return "_" + physical + ":"
}

// driveState sums up what an assisted mount waits to see change in
// physical's drive: what is attached to it, whether a volume is mounted
// there, and who has it allocated.
func (c *Context) driveState(physical string) string {
	a, attached := c.Mounts.AttachmentOf(physical)
	_, mounted := c.Mounts.Lookup(physical)

	var pid uint32

	if c.Devices != nil {
		if d, found := c.Devices.Find(physical); found && d.Allocated() {
			pid = d.PID
		}
	}

	return fmt.Sprintf("%t %q %t %d", attached, a.Path, mounted, pid)
}
