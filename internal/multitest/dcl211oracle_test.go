package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestDcl211Oracle holds DCL to testdata/dcl211, VMS 7.1's answers to
// what DEVIATIONS.md left unconfirmed about it
// (docs/planning/PHASE-211 - deviations round.md, subtask 15): which of
// an expression's faults is reported, lexical functions where the DCL
// Dictionary is silent, a procedure's labels and blocks, the qualifiers
// that a command refuses together, COPY of SYS$INPUT, a mailbox closed
// by its writer, two volumes with one label, and $STATUS after Ctrl/Y
// in a procedure and at the debugger. It runs the probe itself at
// govax, as `govax probe` runs it through the govax connection.
//
// Each case's commands and their output must match VMS's capture,
// vax/dcl211.capture, line for line, once dcl211Normalize has taken out
// what belongs to each system (its name, the time of day, a job's
// table, a mailbox's unit). The cases in dcl211Differences are the ones
// expected to differ, each with its reason; the test fails when one of
// them matches, so the list can't go stale.
//
// Two of VMS's cases ended in the script's recovery, because VMS's
// answer wasn't the one that the script waited for: C12, where LIBRARY
// prompted for a file, as govax's does, and D02, where EXIT at the Ctrl/Y
// level went back to the debugger (dcl211Differences).
func TestDcl211Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	vms, err := termscript.ReadRecord(filepath.Join(dcl211Dir, "vax", "dcl211.capture"))
	if err != nil {
		t.Fatal(err)
	}

	want := exit175Steps(t, vms)

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	// VMS's queue manager was running, which SET ENTRY and STOP/QUEUE's
	// answers show (C15, C17).
	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)
	s.Dispatch("START/QUEUE/MANAGER")

	res, _ := s.RunProbe(filepath.Join(dcl211Dir, "dcl211.probe"), t.TempDir())

	if file := os.Getenv("GOVAX_DCL211_CAPTURE"); file != "" {
		if err := os.WriteFile(file, []byte(res.Capture), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := exit175Steps(t, rec)
	differed := map[string]bool{}

	// verifying is set from the case that left verification on at VMS
	// and off at govax (dcl211Verifying).
	verifying := false

	for _, c := range vms.Cases {
		id := c.ID
		if id == "S00" || id == "Z99" {
			continue // the system's name and version, the files' sizes, the time
		}

		unverify := verifying
		if id == dcl211Verifying {
			verifying = true // from the next case on
		}

		normalize := func(lines []string) []string {
			lines = dcl211Normalize(id, lines)
			if unverify {
				lines = dcl211Unverified(lines)
			}

			return lines
		}

		g, w := got[id], want[id]

		if !slices.EqualFunc(g, w, func(a, b exit175Step) bool { return a.command == b.command }) {
			differed[id] = true

			if _, known := dcl211Differences[id]; !known {
				t.Errorf("%s: the commands are %q, want %q", id, exit175Commands(g), exit175Commands(w))
			}

			continue
		}

		for i := range w {
			gl, wl := normalize(g[i].out), normalize(w[i].out)
			if slices.Equal(gl, wl) {
				continue
			}

			differed[id] = true

			if _, known := dcl211Differences[id]; !known {
				t.Errorf("%s, %s: %s\ngot:\n%s\nwant:\n%s", id, w[i].command, exit175Difference(gl, wl),
					strings.Join(gl, "\n"), strings.Join(wl, "\n"))
			}
		}
	}

	var stale []string

	for id := range dcl211Differences {
		if !differed[id] {
			stale = append(stale, id)
		}
	}

	sort.Strings(stale)

	for _, id := range stale {
		t.Errorf("%s matches VMS now; take it off the differences (%s)", id, dcl211Differences[id])
	}
}

// dcl211Dir is the DCL probe's directory.
var dcl211Dir = filepath.Join("..", "..", "testdata", "dcl211")

// dcl211Differences are the cases whose output differs from VMS's, and
// why.
var dcl211Differences = map[string]string{
	"L11": "CALL of a plain label: VMS 7.1 showed INVCALL at the CALL, ran the lines from the label, showed INVCALL twice at their EXIT, " +
		"and ended the procedure, SET NOON or not; VMS 7.3 (testdata/dcl50's round 6) showed nothing at the CALL and INVCALL once " +
		"at the EXIT, which is what govax does",
	"C12": "LIBRARY with no input file: both systems prompt _File:, byte for byte. VMS's run then waited two minutes for DCL's " +
		"prompt and was recovered with Ctrl/Y and STOP; at govax the script's SYNC is satisfied by the read, so the next " +
		"command, ST, is typed as the file's name",
	"D02": "EXIT at the Ctrl/Y level of an image that runs under the debugger: VMS's debugger takes the forced exit, says " +
		"%DEBUG-I-EXITSTATUS with SS$_CLIFRCEXT, and prompts again, so the probe's case was recovered there; govax ends the " +
		"image and the session (DEVIATIONS.md, a debugger round's)",
}

// dcl211Verifying is the case whose procedure VMS 7.1 ended before its
// SET NOVERIFY, where govax's ran on to it (dcl211Differences). Every
// procedure after it is verified at VMS and not at govax, so the lines
// that verification shows are left out of the cases that follow.
const dcl211Verifying = "L11"

// dcl211Unverified is lines without the ones that SET VERIFY shows: a
// procedure's command lines, which start with a dollar sign.
func dcl211Unverified(lines []string) []string {
	var out []string

	for _, line := range lines {
		if !strings.HasPrefix(line, "$") {
			out = append(out, line)
		}
	}

	return out
}

// Patterns of dcl211Normalize.
var (
	// dcl211Node is a system's name before a device's: SIMVAX$DUA2: and
	// GOVAX$DUA2:.
	dcl211Node = regexp.MustCompile(`(?:SIMVAX|GOVAX)\$`)

	// dcl211Time is an absolute time's text.
	dcl211Time = regexp.MustCompile(`[ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d(\.\d\d)?`)

	// dcl211Job is a job's logical name table.
	dcl211Job = regexp.MustCompile(`LNM\$JOB_[0-9A-F]{8}`)

	// dcl211Mailbox is a mailbox's device name.
	dcl211Mailbox = regexp.MustCompile(`MBA\d+:`)

	// dcl211Equivalence is a device as a logical name's equivalence:
	// VMS's has the node before it, "SIMVAX$DUA2:", where govax writes
	// "_DUA2:" (PLAN.md's candidate phase, the node in device names).
	dcl211Equivalence = regexp.MustCompile(`= "(?:_|(?:SIMVAX|GOVAX)\$)([A-Z]+\d+:)"`)

	// dcl211Blanks is a run of blanks.
	dcl211Blanks = regexp.MustCompile(` {2,}`)
)

// dcl211Normalize is one command's output with what belongs to each
// system taken out of it.
func dcl211Normalize(id string, lines []string) []string {
	out := make([]string, 0, len(lines))

	if mask := dcl211Masks[id]; mask != nil {
		lines = mask(lines)
	}

	for _, line := range lines {
		// The debugger's heading names the system.
		if strings.HasSuffix(line, "GOVAX DEBUG") || strings.Contains(line, "OpenVMS VAX DEBUG Version") {
			line = "<the debugger's heading>"
		}

		line = dcl211Equivalence.ReplaceAllString(line, `= "$1"`)

		if dcl211Node.MatchString(line) {
			// A name of another length moves the columns after it.
			line = dcl211Blanks.ReplaceAllLiteralString(dcl211Node.ReplaceAllLiteralString(line, "NODE$"), "  ")
		}

		line = dcl211Time.ReplaceAllLiteralString(line, "<time>")
		line = dcl211Job.ReplaceAllLiteralString(line, "LNM$JOB_<job>")
		line = dcl211Mailbox.ReplaceAllLiteralString(line, "MBAn:")

		out = append(out, line)
	}

	return out
}

// dcl211Masks take out of a case's output the lines that depend on the
// system it ran at and not on DCL: which devices and processes it has,
// and what its release of VMS knows.
var dcl211Masks = map[string]func([]string) []string{
	// The session's control keys: VMS's account had Ctrl/T enabled.
	"X01": func(lines []string) []string {
		return dcl211After(lines, func(command string) bool {
			return strings.Contains(command, `F$ENVIRONMENT("CONTROL")`) || strings.Contains(command, `F$ENVIRONMENT("NOCONTROL")`)
		}, "<the control keys>")
	},

	// COPY and APPEND of SYS$INPUT in a procedure that VMS verified
	// (dcl211Verifying): image verification shows each data line they
	// read, after the command's own line.
	"I02": func(lines []string) []string {
		var out []string

		for i, line := range lines {
			if i > 0 && (strings.HasPrefix(lines[i-1], "$ COPY") || strings.HasPrefix(lines[i-1], "$ APPEND")) {
				continue
			}

			out = append(out, line)
		}

		return out
	},

	// The debugger's start: VMS's sets the terminal's keypad to
	// application mode and names a character set, for its keypad and
	// screen modes, which govax's debugger lacks.
	"D01": dcl211DebuggerKeypad,
	"D02": dcl211DebuggerKeypad,
	"D03": dcl211DebuggerKeypad,
	"D04": dcl211DebuggerKeypad,

	// The processes: VMS has more than one, and the first of UIC [1,4]
	// there is one with no username. A context symbol's value is the
	// context's own. VMS writes a success message when a UIC is given
	// by an identifier's name, a defect of that release by its look,
	// which govax doesn't copy.
	"X03": func(lines []string) []string {
		var out []string

		for _, line := range lines {
			switch {
			case strings.HasPrefix(line, "more than one process: "):
				line = "more than one process: <the system's>"
			case strings.HasPrefix(line, "PROCESS_CONTEXT >"):
				line = "PROCESS_CONTEXT ><the context>"
			case line == "8 SYSTEM" || line == "8":
				line = "8 <a process's username>"
			case line == "%DCL-S-NORMAL, normal successful completion":
				continue
			}

			out = append(out, line)
		}

		return out
	},

	// The devices: each system has its own, in its own order, so the
	// two lists are left out, and the first tape and the first mailbox.
	"X04": func(lines []string) []string {
		var out []string

		for _, line := range lines {
			if !strings.HasPrefix(line, "  _") {
				out = append(out, line)
			}
		}

		return dcl211After(out, func(command string) bool {
			return strings.Contains(command, `"TAPE"`) || strings.Contains(command, `"MAILBOX"`)
		}, "<the first of them>")
	},

	// FILE_LENGTH_HINT and VERLIMIT are items of later releases, which
	// the DCL Dictionary of 7.3-1 describes and VMS 7.1 doesn't know.
	"X05": func(lines []string) []string {
		var out []string

		for i := 0; i < len(lines); i++ {
			line := lines[i]

			switch {
			case strings.HasPrefix(line, "  FILE_LENGTH_HINT >"), strings.HasPrefix(line, "  VERLIMIT >"):
				continue
			case strings.HasPrefix(line, "%DCL-W-IVKEYW,") && i+1 < len(lines) &&
				(lines[i+1] == ` \FILE_LENGTH_HINT\` || lines[i+1] == ` \VERLIMIT\`):
				i++

				continue
			}

			out = append(out, line)
		}

		return out
	},
}

// dcl211DebuggerKeypad is lines without the escape sequences that VMS's
// debugger writes when it starts and ends: ESC ) 0 and ESC = (DECKPAM)
// on a line of their own, and ESC > (DECKPNM), which the capture puts
// with whatever is written next.
func dcl211DebuggerKeypad(lines []string) []string {
	var out []string

	for _, line := range lines {
		line = strings.ReplaceAll(strings.ReplaceAll(line, "<ESC>)0<ESC>=", ""), "<ESC>>", "")
		if line == "" {
			continue
		}

		out = append(out, line)
	}

	return out
}

// dcl211After replaces the output of each verified command that asks
// what depends on the system (the lines after it, up to the next
// command) with text.
func dcl211After(lines []string, asks func(command string) bool, text string) []string {
	var out []string

	for i := 0; i < len(lines); i++ {
		out = append(out, lines[i])

		if !strings.HasPrefix(lines[i], "$ ") || !asks(lines[i]) {
			continue
		}

		out = append(out, text)

		for i+1 < len(lines) && !strings.HasPrefix(lines[i+1], "$ ") {
			i++
		}
	}

	return out
}
