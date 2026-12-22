package rms

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// Reel stepping: a tape drive with a stacker (docs/planning/PHASE-203 -
// tapes milestone.md, Decision 3).
//
// DEC's tape loaders held a stack of cartridges and loaded the next
// when the drive unloaded one, so that a backup could run across reels
// with no operator at the drive. govax's stacker is a series of reel
// files named alike but for a number: WEEKLY_01.TAP, WEEKLY_02.TAP, and
// so on. A reel attached with stepping (SYSMAN's CONTAINER ATTACH/STEP,
// the command line's --attach-step) carries a ReelStepper, and when the
// reel is unloaded (TapeUnit.Unload: IO$_UNLOAD, DISMOUNT, a volume
// set's switch to its next reel), the stepper is called, with the reel
// out of the drive, to load the next of the series.
//
// rms only calls the stepper. Which file comes next, whether it may be
// attached, and who is told are decided by the stepper, which dclcmd
// makes (containers.go) from the attach that asked for stepping, so a
// step is an attach under the same rules as the first.
//
// A reel the stepper loads is marked as the stacker's (Attachment's
// Stacked), which a volume set's switch reads (ReelStacked): a reel the
// stacker loaded is taken as the operator's answer, with nobody asked.

// ReelStepper loads the next reel of a series into device's drive, the
// reel unloaded having been the attachment unloaded. It is called with
// the drive empty. A series that ends (no next file, or one that can't
// be attached) leaves the drive empty; the stepper tells whoever it
// tells, since an unload's caller has nothing to do with it.
type ReelStepper func(t *MountTable, device string, unloaded Attachment)

// NextReelName is the name after name in a series of reels: the last
// run of digits in its file name (not its directory, and not its type)
// counted up by one, its width kept, so WEEKLY_01.TAP is followed by
// WEEKLY_02.TAP and REEL9.TAP by REEL10.TAP. ok is false for a name
// with no digits, which is no series.
func NextReelName(name string) (next string, ok bool) {
	dir, base := splitLastElement(name)

	stem, ext := base, ""
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		stem, ext = base[:i], base[i:]
	}

	end := strings.LastIndexFunc(stem, isDigit) + 1
	if end == 0 {
		return "", false
	}

	start := strings.LastIndexFunc(stem[:end], func(r rune) bool { return !isDigit(r) }) + 1
	digits := stem[start:end]

	n, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		return "", false
	}

	counted := strconv.FormatUint(n+1, 10)
	if len(counted) < len(digits) {
		counted = strings.Repeat("0", len(digits)-len(counted)) + counted
	}

	return dir + stem[:start] + counted + stem[end:] + ext, true
}

// splitLastElement splits a container's name into what comes before its
// last element (a host directory, with its separator; empty for a name
// from the container list) and the element itself.
func splitLastElement(name string) (string, string) {
	i := strings.LastIndexAny(name, "/"+string(filepath.Separator))

	return name[:i+1], name[i+1:]
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// ReelStacked reports whether the reel in device's drive is one the
// stacker loaded, and whether it is blank (no data on it at all), for a
// volume set's switch: a reel the stacker loaded is the operator's
// answer, and a blank one is to be initialized with the label asked
// for.
func (t *MountTable) ReelStacked(device string) (stacked, blank bool) {
	a, ok := t.attached[normalizeDeviceName(device)]
	if !ok || a.tape == nil || !a.Stacked {
		return false, false
	}

	return true, a.tape.End() == 0
}

// stepReel calls the stepper of a, the reel just unloaded from device's
// drive, if it has one.
func (t *MountTable) stepReel(device string, a *attachment) {
	if a.step != nil {
		a.step(t, device, a.Attachment)
	}
}

// NextVolumeLabel is the label of relative volume n of a set whose
// volume before it was labeled last, when nothing else gives one: the
// first four characters of last, padded with underscores, and n in two
// digits, so MV0001's next is MV0002, as BACKUP's manual describes
// /LABEL. A stacker's blank reel is initialized with it when a volume
// set's switch asks for a new volume with no label.
func NextVolumeLabel(last string, n int) string {
	stem := strings.ToUpper(strings.TrimSpace(last))
	stem = stem[:min(len(stem), 4)]

	for len(stem) < 4 {
		stem += "_"
	}

	return fmt.Sprintf("%s%02d", stem, n%100)
}
