package dclcmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/hostpath"
	"github.com/tucats/govax/internal/rms"
)

// A tape drive's stacker (docs/planning/PHASE-203 - tapes milestone.md,
// Decision 3; rms's reelstep.go): the stepper an attach with Step gives
// its reel, which loads the next reel of the series when that one is
// unloaded.
//
// Each step is an attach under the rules of the attach that asked for
// stepping, decided once, when that attach was:
//
//   - A trusted attach's series (the command line's --attach-step) is
//     trusted: each next file is attached as the first was, with nothing
//     checked but the drive and the file.
//   - A series named from the container list stays in the list: each
//     next name is looked up in it, read again for each step, and a name
//     it doesn't have, or a list that can't be read, ends the series.
//   - A series named by host paths was let through the host gate, with
//     OPER, by the first attach; a step changes only the number in the
//     file's name, so it reaches a file in the same directory.
//
// So a step reaches nothing the first attach couldn't. The next file is
// made, blank, only when the first attach had Create; without it, a
// file that doesn't exist ends the series, leaving the drive empty, as
// a stacker with no more cartridges leaves its drive.
//
// The operators are told of each reel the stacker loads, and of a series
// that ends, by the process that asked for the stepping, as they are
// told of its attaches (corevms's ContainerStepped,
// ContainerSeriesEnded).

// maxStackerCreated is the most blank reels one series creates with
// Create. Each DISMOUNT steps the drive, so without a limit anyone who
// may mount the drive could make host files, each up to the reel's
// capacity, without end (docs/SECURITY.md, S3-3). An operator who wants
// more attaches the series again.
const maxStackerCreated = 99

// reelStepper is the stepper for the series that req starts: its first
// reel named from the container list when listed, its capacity
// capacity.
func (c *Context) reelStepper(req ContainerRequest, listed bool, capacity int64) rms.ReelStepper {
	// step refers to itself: each reel it loads gets the same stepper,
	// so the series goes on from reel to reel.
	var step rms.ReelStepper

	// made counts the blank reels the series has created (Create), at
	// most maxStackerCreated.
	made := 0

	step = func(t *rms.MountTable, device string, unloaded rms.Attachment) {
		next, ok := rms.NextReelName(unloaded.Name)
		if !ok {
			return
		}

		opts := rms.AttachOptions{Name: next, Path: next, WriteLocked: req.WriteLocked, Kind: unloaded.Kind,
			Tape: true, Capacity: capacity, Create: req.Create, LockIfReadOnly: true, Step: step, Stacked: true}

		if listed {
			reason, found := c.listedStep(&opts)
			if !found {
				c.seriesEnded(device, unloaded, reason)

				return
			}
		} else {
			opts.Class = c.listedClass(next)
		}

		missing := false
		if full, err := hostpath.Expand(opts.Path); err == nil {
			_, err := os.Stat(full)
			missing = errors.Is(err, fs.ErrNotExist)
		}

		switch {
		case missing && !opts.Create:
			c.seriesEnded(device, unloaded, "")

			return
		case missing && made >= maxStackerCreated:
			c.seriesEnded(device, unloaded, fmt.Sprintf("the series has created %d blank reels, the most it may", maxStackerCreated))

			return
		}

		a, err := c.attach(device, opts)
		if err != nil {
			reason := rms.ExplainOwn(err, false).Error()
			if errors.Is(err, hostlock.ErrLocked) {
				reason = "the next reel is in use by another govax session"
			}

			c.seriesEnded(device, unloaded, reason)

			return
		}

		if missing {
			made++
		}

		if c.RTL != nil {
			c.RTL.ContainerStepped(device, a.Name, a.Path, a.WriteLocked)
		}
	}

	return step
}

// listedStep finds opts' container, the next of a series from the
// container list, in the list, read again: its path, class, and write
// lock put in opts. found is false, with the reason to tell the
// operators, when the list can't be read or has no such container.
func (c *Context) listedStep(opts *rms.AttachOptions) (reason string, found bool) {
	list, err := c.ContainerList()
	if err != nil || list == nil {
		return "the container list can't be used", false
	}

	entry, ok := list.Lookup(opts.Name)
	if !ok {
		return "", false
	}

	opts.Name, opts.Path, opts.Class = entry.Name, entry.Path, entry.Class
	opts.WriteLocked = opts.WriteLocked || entry.WriteLocked

	return "", true
}

// seriesEnded tells the operators that the stacker of device has no reel
// to load after unloaded, for reason ("" when the next file simply
// isn't there).
func (c *Context) seriesEnded(device string, unloaded rms.Attachment, reason string) {
	if c.RTL != nil {
		c.RTL.ContainerSeriesEnded(device, unloaded.Name, unloaded.Path, reason)
	}
}
