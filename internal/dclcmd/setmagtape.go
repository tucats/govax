package dclcmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET MAGTAPE (docs/planning/PHASE-202 - image and incremental
// backup.md, subtask 20): a tape mounted foreign positioned by files or
// blocks, given a tape mark, rewound, or unloaded, and its drive's
// characteristics set, as VMS 7.1's SET MAGTAPE did them
// (testdata/mag202). Each function is the magtape driver's, issued
// through corevms's Magtape as SET's $QIO would issue it, so a skip ends
// where a program's would and counts as one operation on the device.
//
// What VMS 7.1 showed:
//
//   - Without /LOG, SET MAGTAPE says nothing and $STATUS is %X10000001.
//     With /LOG, each function done is reported, and $STATUS is the
//     first message's condition:
//
//     %SET-I-DEVSET1, MUA0: set to /REWIND          (%X107781FB)
//     %SET-I-DEVSET2, MUA0: set to /SKIP_FILES = 1  (%X10778203)
//     %SET-I-EOFSET, end of file written on MUA0:   (%X1077821B)
//
//     The device is named as typed. /SKIP=BLOCK and /SKIP=RECORD both
//     report /SKIP_RECORDS (K03).
//
//   - A function that fails ends the command, with NOTSET and the
//     driver's status under it, %X1077808A in $STATUS:
//
//     %SET-E-NOTSET, error modifying MUA0:
//     -SYSTEM-W-ENDOFFILE, end of file
//
//     /SKIP=BLOCK or RECORD that meets a tape mark fails so, the tape
//     past the mark (K02, K03); /SKIP=FILES:n that meets the logical end
//     of the volume fails with ENDOFVOLUME, the tape between its two
//     tape marks (K01's FILES:10). /SKIP=END_OF_TAPE goes to that same
//     place and succeeds (K04). A skip backward that reaches the
//     beginning of the tape succeeds there (K02's FILES:-5, K03's
//     BLOCK:-5). A count is a word, as the driver reads it: 32,768 is
//     -32,768 (K03, from BOT, where it ran back and stayed).
//
//   - The functions go in a fixed order: /DENSITY, /LOGSOFT, and
//     /MEDIA_FORMAT (each a set of the drive's characteristics), /SKIP,
//     /END_OF_FILE, /REWIND, then /UNLOAD. /SKIP before /REWIND is K04's;
//     the rest is unconfirmed.
//
//   - /RETENSION with /REWIND or /UNLOAD is tried first, and a TU81
//     can't: %SET-I-NORETENSION, then the function without it (Q01).
//
//   - The refusals of the device are corevms's MagtapeDevice's, in its
//     order (X01, X02); a drive whose reel /UNLOAD took out answers
//     VOLINV, the tape still mounted (U01).

// SetMagtapeOptions are SET MAGTAPE's parameter and qualifiers.
type SetMagtapeOptions struct {
	// Device is the drive as typed.
	Device string

	// Density is /DENSITY's value, when HasDensity.
	Density    string
	HasDensity bool

	// LogSoft is /LOGSOFT (true) or /NOLOGSOFT (false), nil when neither
	// was given.
	LogSoft *bool

	// MediaFormat is /MEDIA_FORMAT's keyword, COMPACTION or
	// NOCOMPACTION, when HasMediaFormat.
	MediaFormat    string
	HasMediaFormat bool

	// Skip is /SKIP's keyword (BLOCKS, END_OF_TAPE, FILES, RECORDS), and
	// SkipCount its count as typed ("" for none).
	Skip      string
	SkipCount string

	// EndOfFile, Rewind, Retension, Unload, and Log are their qualifiers.
	EndOfFile, Rewind, Retension, Unload, Log bool
}

// SET MAGTAPE's messages' conditions (mag202).
var (
	setDevSet1     = setStatus("", 63, 3)
	setDevSet2     = setStatus("", 64, 3)
	setEOFSet      = setStatus("", 67, 3)
	setNoRetension = setStatus("", 118, 3)
	setTapeNotSet  = setStatus("", 17, 2)
	setInvQuaVal   = setStatus("INVQUAVAL", 0, 2)
)

// The densities VMS 7.1's SET MAGTAPE took: 800, 1600, and 6250 bits per
// inch (D01, which refused DEFAULT, TK50, and 16; 833 and the cartridge
// drives' names unconfirmed, refused here).
var magtapeDensities = map[string]bool{"800": true, "1600": true, "6250": true}

// magtapeEndOfTape is the count of each skip /SKIP=END_OF_TAPE makes: as
// many files as a skip can, until the logical end of the volume stops it.
const magtapeEndOfTape = 32767

// SetMagtape is SET MAGTAPE.
func (c *Context) SetMagtape(o SetMagtapeOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	// The values first: SET's own INVQUAVAL.
	if o.HasDensity && !magtapeDensities[strings.ToUpper(o.Density)] {
		return c.magtapeInvalid(o.Density, "DENSITY")
	}

	if _, err := magtapeSkipCount(o); err != nil {
		return c.magtapeInvalid(o.SkipCount, "SKIP")
	}

	shown := strings.ToUpper(strings.TrimSpace(o.Device))

	physical, st := c.RTL.MagtapeDevice(o.Device)
	if st != 0 {
		return c.magtapeNotSet(shown, st)
	}

	run := magtapeRun{c: c, o: o, physical: physical, shown: shown}

	if !run.do() {
		return c.magtapeNotSet(shown, run.failure)
	}

	if run.status == 0 {
		return nil
	}

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: run.status | stsInhibitMsg, Text: "SET MAGTAPE succeeded"})
}

// magtapeSkipCount is /SKIP's count: 0 for END_OF_TAPE and for a
// keyword given none (VMS 7.1 took /SKIP=FILES, K04; what it did with it
// unconfirmed), else the decimal count typed, which an error refuses.
func magtapeSkipCount(o SetMagtapeOptions) (int, error) {
	if o.Skip == "" || o.Skip == "END_OF_TAPE" || o.SkipCount == "" {
		return 0, nil
	}

	n, err := strconv.ParseInt(strings.TrimSpace(o.SkipCount), 10, 32)

	return int(n), err
}

// magtapeRun is one SET MAGTAPE's functions done in turn.
type magtapeRun struct {
	c        *Context
	o        SetMagtapeOptions
	physical string
	shown    string

	// status is the first message's condition, 0 for none; failure the
	// status of the function that failed.
	status  uint32
	failure uint32
}

// do carries out o's functions in order, reporting each with /LOG. It
// returns false at the first that fails, its status in failure.
func (r *magtapeRun) do() bool {
	o := r.o

	if o.HasDensity && !r.setMode(setDevSet2, "/DENSITY = "+strings.ToUpper(o.Density)) {
		return false
	}

	if o.LogSoft != nil {
		text := "/LOGSOFT"
		if !*o.LogSoft {
			text = "/NOLOGSOFT"
		}

		if !r.setMode(setDevSet1, text) {
			return false
		}
	}

	if o.HasMediaFormat && !r.setMode(setDevSet2, "/MEDIA_FORMAT = "+strings.ToUpper(o.MediaFormat)) {
		return false
	}

	if o.Skip != "" && !r.skip(o) {
		return false
	}

	if o.EndOfFile && !r.endOfFile() {
		return false
	}

	if o.Rewind && !r.position(corevms.MagtapeRewind, "/REWIND") {
		return false
	}

	if o.Unload && !r.position(corevms.MagtapeUnload, "/UNLOAD") {
		return false
	}

	return true
}

// setMode is a set of the drive's characteristics, reported with
// condition and text.
func (r *magtapeRun) setMode(condition uint32, text string) bool {
	if !r.call(corevms.MagtapeSetMode, 0, false) {
		return false
	}

	r.devSet(condition, text)

	return true
}

// skip is /SKIP.
func (r *magtapeRun) skip(o SetMagtapeOptions) bool {
	if o.Skip == "END_OF_TAPE" {
		for {
			st := r.c.RTL.Magtape(r.physical, corevms.MagtapeSkipFiles, magtapeEndOfTape, false)
			if st == ssEndOfVolume {
				break
			}

			if st&1 == 0 {
				r.failure = st

				return false
			}
		}

		r.devSet(setDevSet1, "/END_OF_TAPE")

		return true
	}

	count, _ := magtapeSkipCount(o)

	fn, name := corevms.MagtapeSkipFiles, "/SKIP_FILES"
	if o.Skip != "FILES" {
		fn, name = corevms.MagtapeSkipRecords, "/SKIP_RECORDS"
	}

	if !r.call(fn, count, false) {
		return false
	}

	// Back over files, the driver stops before the last tape mark; SET
	// MAGTAPE ends past it, at the start of the file, unless the skip ran
	// into BOT (K02).
	if fn == corevms.MagtapeSkipFiles && int16(count) < 0 && !r.c.RTL.MagtapeAtBOT(r.physical) {
		if st := r.c.RTL.Magtape(r.physical, corevms.MagtapeSkipRecords, 1, false); st != ssEndOfFile {
			r.failure = st

			return false
		}
	}

	r.devSet(setDevSet2, fmt.Sprintf("%s = %d", name, count))

	return true
}

// endOfFile is /END_OF_FILE: two tape marks written, the logical end of
// the volume, and the tape back over the second, between them, where the
// next file would start. VMS 7.1's reel had both after the command
// (mag202's E01: three tape marks after the third file's record, where
// the file's own and one more had been); where it left the tape is
// unconfirmed, the next operation having been a rewind.
func (r *magtapeRun) endOfFile() bool {
	for range 2 {
		if !r.call(corevms.MagtapeWriteMark, 0, false) {
			return false
		}
	}

	if st := r.c.RTL.Magtape(r.physical, corevms.MagtapeSkipRecords, -1, false); st != ssEndOfFile {
		r.failure = st

		return false
	}

	r.log(setEOFSet, "SET-I-EOFSET, end of file written on "+r.shown)

	return true
}

// position is /REWIND or /UNLOAD (fn), tried with /RETENSION first when
// it was given: a drive that can't retension says so and does fn
// without it.
func (r *magtapeRun) position(fn corevms.MagtapeFunction, text string) bool {
	if r.o.Retension {
		st := r.c.RTL.Magtape(r.physical, fn, 0, true)

		switch {
		case st == ssIllIOFunc:
			r.message(setNoRetension, "SET-I-NORETENSION, function not available on "+r.shown+"; /RETENSION ignored")
		case st&1 == 0:
			r.failure = st

			return false
		default:
			r.devSet(setDevSet1, text)

			return true
		}
	}

	if !r.call(fn, 0, false) {
		return false
	}

	r.devSet(setDevSet1, text)

	return true
}

// call issues fn, keeping its status in failure when it fails.
func (r *magtapeRun) call(fn corevms.MagtapeFunction, count int, retension bool) bool {
	st := r.c.RTL.Magtape(r.physical, fn, count, retension)
	if st&1 == 0 {
		r.failure = st

		return false
	}

	return true
}

// devSet reports "device set to text" with /LOG.
func (r *magtapeRun) devSet(condition uint32, text string) {
	ident := "DEVSET1"
	if condition == setDevSet2 {
		ident = "DEVSET2"
	}

	r.log(condition, "SET-I-"+ident+", "+r.shown+" set to "+text)
}

// log is a message /LOG shows.
func (r *magtapeRun) log(condition uint32, text string) {
	if r.o.Log {
		r.message(condition, text)
	}
}

// message shows text, its condition the command's status if it is the
// first.
func (r *magtapeRun) message(condition uint32, text string) {
	r.c.Printf("%%%s\n", text)

	if r.status == 0 {
		r.status = condition
	}
}

// magtapeNotSet reports NOTSET for the device as typed, the reason on the
// line under it.
func (c *Context) magtapeNotSet(shown string, reason uint32) error {
	c.Printf("%%SET-E-NOTSET, error modifying %s\n%s\n", shown, ConditionLine(reason))

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: setTapeNotSet | stsInhibitMsg, Text: "SET MAGTAPE failed"})
}

// magtapeInvalid reports a qualifier's bad value:
//
//	%SET-E-INVQUAVAL, value 'X' invalid for /SKIP qualifier
func (c *Context) magtapeInvalid(value, qualifier string) error {
	c.Printf("%%SET-E-INVQUAVAL, value '%s' invalid for /%s qualifier\n", strings.ToUpper(value), qualifier)

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: setInvQuaVal | stsInhibitMsg, Text: "SET MAGTAPE failed"})
}

// The driver's statuses SET MAGTAPE tells apart.
var (
	ssEndOfVolume = vmsdef.Symbols["SS$_ENDOFVOLUME"]
	ssEndOfFile   = vmsdef.Symbols["SS$_ENDOFFILE"]
	ssIllIOFunc   = vmsdef.Symbols["SS$_ILLIOFUNC"]
)
