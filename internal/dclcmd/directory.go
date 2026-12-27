package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file implements the console DIRECTORY command
// (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 5) — the
// operator-facing half of "list the files on a mounted volume". The actual
// listing logic (glob-matching, per-directory grouping, /FULL/FILE/SIZE/DATE
// formatting) already lives in the sibling internal/rms package's
// Session.Directory (internal/rms/directory.go, this same subtask); this file
// is a thin, console-specific layer on top of it, mirroring default.go's
// SetDefault/ShowDefault wrappers around internal/rms.Session.
//
// # A note for a reader new to Go
//
// The method below has the receiver "(c *Context)", meaning it's called as
// c.Directory(...) on a *Context value — see context.go's Context type
// for what state it reads (c.ContainerSession). Unlike ShowDefault (which
// prints unconditionally, since internal/rms.Session.DefaultString never
// fails), Directory has to check for two different kinds of failure
// first — see its own doc comment below for why they're reported as two
// different VMS statuses rather than collapsed into one.

// Directory prints the listing of every file matching specText (see
// internal/rms.Session.Directory's own doc comment for exactly how
// specText is resolved, and what opts controls) to the console's output
// stream.
//
// internal/rms.Session.Directory's failures are told apart here so each is
// reported as the VMS status a real operator would actually see for that
// specific condition, rather than one generic error for both:
//
//   - specText naming a device with nothing currently mounted on it
//     surfaces as an *rms.NotMountedError (recognized here via errors.As,
//     not by inspecting error text) and is reported as SS_DEVNOTMOUNT,
//     matching Context.Dismount's own status for the same underlying
//     condition.
//   - Anything else — a malformed file specification, or a genuine
//     failure reading a matched file's header while gathering size/date
//     detail — is reported as CLI_BADFILESPEC, matching Context.
//     SetDefault's own status for a bad file specification (the CLI
//     facility, not SYS, since these are argument-validation problems
//     rather than a device/volume state problem).
func (c *Context) Directory(specText string, opts rms.DirectoryOptions) error {
	return c.DirectoryTo(specText, opts, "", SelectionQualifiers{})
}

// DirectoryTo is Directory with /OUTPUT: the listing goes to the file
// output names (default type LIS) in place of the console, or to the
// console when output is "" (DIRECTORY/OUTPUT with no file: the DCL
// Dictionary, and VMS 7.3 in testdata/msg157's B01). A partial file
// specification, a device or directory alone, names DIRECTORY.LIS there
// (directoryOutputName). sel is
// the file selection qualifiers, which choose among the files found; a
// time or UIC they can't read ends the command before anything is
// listed. Nothing selected is NOFILES, as nothing found is (unconfirmed:
// the phase's probe).
func (c *Context) DirectoryTo(specText string, opts rms.DirectoryOptions, output string, sel SelectionQualifiers) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	selection, err := c.FileSelection(sel)
	if err != nil {
		return err
	}

	opts.Selection = selection

	// At a terminal, /FULL's file attributes line keeps within its width
	// (rms's writeAttributeItems); in a file it doesn't.
	if output == "" && c.RTL != nil {
		if s, st := c.RTL.TerminalSettings("SYS$OUTPUT"); st == 0 {
			opts.Width = int(s.Width)
		}
	}

	// Owners and ACEs are named from the rights database, as VMS 7.1's
	// DIRECTORY named them ("[PROT93,PROT93A]": docs/planning/PHASE-93 -
	// file protection.md, A.4's "Display").
	names := rightsNames{c}

	if opts.OwnerName == nil {
		opts.OwnerName = func(uic uint32) string { return security.IdentifierText(uic, names) }
	}

	if opts.ACEText == nil {
		opts.ACEText = func(ace []byte) string { return security.FormatACE(ace, names, nil) }
	}

	// An element of a list whose directory doesn't exist: OPENIN in its
	// place, and the listing goes on (testdata/backup69's round 2).
	if opts.Missing == nil {
		opts.Missing = func(e *rms.DCLFileError) string {
			return "%DIRECT-E-OPENIN, error opening " + e.Name + " as input\n" + StatusLines(e.Status, e.STV) + "\n"
		}
	}

	// A host name: DIRECTORY lists volume files only (hostNameCondition).
	for _, element := range strings.Split(specText, ",") {
		if cond, ok := c.hostNameCondition(element); ok {
			return directoryOpenFailure(cond.Name, cond.Status, cond.STV)
		}
	}

	text, found, err := c.ContainerSession.Directory(specText, opts)
	if err != nil {
		if lnmErr := logicalNameFailure(err); lnmErr != nil {
			return lnmErr
		}

		var notMounted *rms.NotMountedError
		if errors.As(err, &notMounted) {
			// Another job's private volume, which VMS 7.1 showed as
			// OPENIN and RMS$_DNR, with $STATUS RMS$_DNR
			// (testdata/vol148's J01).
			if notMounted.Refused != 0 {
				return directoryDeviceFailure(c.ContainerSession.DirectoryName(specText), rmsDNR)
			}

			// A device that doesn't exist at all, a name no logical name
			// translates (VMS 7.1's DIRECTORY DISK$V148A: of a name in
			// another job's table: J02). One that holds no files, the
			// null device or a mailbox, is SS$_NOTFILEDEV, as VMS 7.1's
			// DIRECTORY NLA0: and MBA1: said it, $STATUS %X100001CC.
			if c.Devices != nil {
				d, found := c.Devices.Find(notMounted.Device)
				if !found {
					return directoryDeviceFailure(c.ContainerSession.DirectoryName(specText), rmsDEV)
				}

				if !d.FileStructured() {
					return directoryOpenFailure(c.ContainerSession.DirectoryName(specText), ssNotFileDev, 0)
				}
			}

			// A device the system has with nothing mounted (unconfirmed:
			// no probe showed DIRECTORY of one).
			return directoryDeviceFailure(c.ContainerSession.DirectoryName(specText), rmsDNR)
		}

		var bad *rms.NameError
		if errors.As(err, &bad) {
			return directoryOpenFailure(strings.ToUpper(bad.Spec), bad.Status, 0)
		}

		// A directory the process's protection keeps it from searching
		// (docs/planning/PHASE-93 - file protection.md, A.4).
		if _, denied := rms.IsDenied(err); denied {
			return directoryOpenFailure(c.ContainerSession.DirectoryName(specText), rmsPRV, 0)
		}

		// A volume of a tape set that the operators refused, or that no
		// one could load: RMS$_FND over SS$_ABORT, as VMS 7.1's DIRECTORY
		// reported after a REMOUNT aborted (testdata/rms200b's third run).
		if cond, ok := c.tapeVolumeAborted(err, specText, true); ok {
			return directoryOpenFailure(cond.Name, cond.Status, cond.STV)
		}

		return vmserrors.Wrap(vmserrors.CLI_BADFILESPEC, err, specText)
	}

	if !found {
		if missing := c.ContainerSession.DirectoryMissing(specText); missing != nil {
			return directoryOpenFailure(missing.Name, missing.Status, missing.STV)
		}
	}

	if output == "" {
		c.Printf("%s", text)
	} else if err := c.writeDirectoryListing("DIRECT-F", directoryOutputName(output), text); err != nil {
		return err
	}

	// NOFILES is shown, but $STATUS is RMS$_FNF, the reason, at NOFILES's
	// severity, W, its message marked shown: %X10018290, as VMS 7.1 left
	// it (testdata/bat98's DELME.COM; testdata/sel139's F$MESSAGE was
	// %RMS-W-FNF).
	if !found {
		return vmserrors.ConditionError{Status: vmsdef.Symbols["RMS$_FNF"]&^7 | stsInhibitMsg, Text: "DIRECT-W-NOFILES, no files found"}
	}

	return nil
}

// ssNotFileDev is SS$_NOTFILEDEV, a device that holds no files.
var ssNotFileDev = vmsdef.Symbols["SS$_NOTFILEDEV"]

// directoryOpenFailure is DIRECTORY's OPENIN, an error, for a name it can't
// look in, as VMS 7.1 showed it (testdata/lnm91):
//
//	%DIRECT-E-OPENIN, error opening BASE:[NOSUCH]*.*;* as input
//	-RMS-E-DNF, directory not found
//	-SYSTEM-W-NOSUCHFILE, no such file
//
// $STATUS is RMS's condition, marked shown, as VMS 7.1's DIRECTORY left
// it for every OPENIN a probe showed (testdata/msg157's F07, vol148's
// J01 and J02).
func directoryOpenFailure(name string, status, stv uint32) error {
	text := "DIRECT-E-OPENIN, error opening " + name + " as input\n" + StatusLines(status, stv)

	return vmserrors.ConditionError{Status: status | stsInhibitMsg, Text: text}
}

// directoryOutputName is DIRECTORY's /OUTPUT file output, DIRECTORY its
// name when output gives a device or directory and no name, as the DCL
// Dictionary says (/OUTPUT=[KIER]). A host name and the null device
// (writeDirectoryListing) are used as given.
func directoryOutputName(output string) string {
	if strings.HasPrefix(output, `"`) || nullDevice(output) {
		return output
	}

	if strings.HasSuffix(output, "]") || strings.HasSuffix(output, ">") || strings.HasSuffix(output, ":") {
		return output + "DIRECTORY"
	}

	return output
}

// writeDirectoryListing writes text, DIRECTORY's listing, as the text
// file name names, its type LIS unless it gives one. A file that can't be
// made is the OPENOUT of the utility whose message prefix is prefix
// ("DIRECT-F", "SEARCH-E": outputFailure), or for prefix "" (BACKUP/LIST,
// whose messages are BACKUP's own) RMS's condition. The null device, NL:,
// takes the text and keeps none of it, as VMS's does (VMS 7.1:
// BACKUP/LIST=NL: in testdata/bck196's A01 and B cases).
func (c *Context) writeDirectoryListing(prefix, name, text string) error {
	if nullDevice(name) {
		return nil
	}

	s := c.ContainerSession

	out, err := s.LocateOutput(name, false)
	if err != nil {
		if prefix != "" {
			return c.outputFailure(prefix, err, name, ".LIS")
		}

		return FileFailure(err, name)
	}

	out = out.WithDefaultType("LIS")

	var records [][]byte

	if text != "" {
		for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
			records = append(records, []byte(line))
		}
	}

	if _, err := s.CreateRecordFile(out, rms.TextRecords, records); err != nil {
		if prefix != "" {
			return c.outputFailure(prefix, err, name, ".LIS")
		}

		return objectFailureAs(vmserrors.CLI_BADFILESPEC, err, out.Name)
	}

	return nil
}

// rmsDNR is RMS$_DNR, "device not ready, not mounted, or unavailable":
// with RMS$_DEV (rename.go's), the statuses of a device DIRECTORY can't
// use.
var rmsDNR = vmsdef.Symbols["RMS$_DNR"]

// directoryDeviceFailure is DIRECTORY's OPENIN for name, on a device it
// can't use, with the RMS status status, which is $STATUS too (with its
// message marked shown), as VMS 7.1 left it (testdata/vol148's J01 and
// J02):
//
//	%DIRECT-E-OPENIN, error opening DUA2:[000000]*.*;* as input
//	-RMS-E-DNR, device not ready, not mounted, or unavailable
func directoryDeviceFailure(name string, status uint32) error {
	text := "DIRECT-E-OPENIN, error opening " + name + " as input\n" + ConditionLine(status)

	return vmserrors.ConditionError{Status: status | stsInhibitMsg, Text: text}
}

// DirectorySizeMode is /SIZE's value as an rms.SizeMode: USED,
// ALLOCATION, or ALL, or an abbreviation; another is CLI_IVKEYW.
func DirectorySizeMode(value string) (rms.SizeMode, error) {
	key := strings.ToUpper(strings.TrimSpace(value))
	modes := map[string]rms.SizeMode{"USED": rms.SizeUsed, "ALLOCATION": rms.SizeAllocation, "ALL": rms.SizeAll}

	if mode, ok := modes[key]; ok {
		return mode, nil
	}

	var matches []rms.SizeMode

	for name, mode := range modes {
		if key != "" && strings.HasPrefix(name, key) {
			matches = append(matches, mode)
		}
	}

	if len(matches) != 1 {
		return 0, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, key)
	}

	return matches[0], nil
}
