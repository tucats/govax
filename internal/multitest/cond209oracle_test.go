package multitest_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestCond209Oracle holds the condition dispatcher to testdata/cond209,
// VMS 7.1's answers to what the search for a condition handler does
// about a handler that can't be called, a saved FP that names no frame,
// $EXIT on a stack written over, SYS$SRCHANDLER reached with nothing
// being dispatched, and a store through a pointer that was never set
// (docs/planning/PHASE-209 - a process's failure.md, subtask 3). It runs
// the probe itself at govax, as `govax probe` runs it through the govax
// connection: CD209, CS209A, and CS209B assembled and linked there, each
// case's image run, then ST and SHOW TIME.
//
// Each case's commands and their output must match VMS's capture,
// vax/cond209.capture, line for line once cond209Normalize has taken out
// what belongs to each system (its own addresses, what its stack and
// registers held).
//
// It runs twice. With paging on, as VMS has it, every case matches: the
// user stack grows down to any address in P1 that user mode touches, so
// X3's and X4's handler at ^X7F7F7F7F can be called, in pages of zeros,
// and its first instruction is the reserved opcode VMS reported. With
// paging off, govax's default, the stack's size is fixed, the call of
// that handler is an access violation, and those two cases end as the
// other handlers that can't be called do (cond209FixedStack).
func TestCond209Oracle(t *testing.T) {
	testproc.Parallel(t)

	vms, err := termscript.ReadRecord(filepath.Join(cond209Dir, "vax", "cond209.capture"))
	if err != nil {
		t.Fatal(err)
	}

	want := exit175Steps(t, vms)

	for _, id := range cond209Cases {
		if len(want[id]) == 0 {
			t.Fatalf("VMS's record has no case %s", id)
		}
	}

	t.Run("paging", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		cond209Run(t, want, map[string]string{"vax.sysgen.paging.enable": "true"}, nil)
	})

	t.Run("fixed stack", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		cond209Run(t, want, nil, cond209FixedStack)
	})
}

// cond209FixedStack are the cases whose output differs from VMS's with
// paging off, and why.
var cond209FixedStack = map[string]string{
	"X4": "the handler at 7F7F7F7F can't be read where the user stack doesn't grow: an access violation in the search",
	"X3": "the same",
}

// cond209Run runs the probe at a govax with settings and compares each
// case's steps with VMS's, want. differences are the cases expected to
// differ, and why; the run fails when one of them matches, so the list
// can't go stale. Such a case must still end as an error in the search
// does: the last chance handler's dump, the exit handler run, and DCL
// going on.
func cond209Run(t *testing.T, want map[string][]exit175Step, settings, differences map[string]string) {
	t.Helper()

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true, Settings: settings})

	res, _ := s.RunProbe(filepath.Join(cond209Dir, "cond209.probe"), t.TempDir())
	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := exit175Steps(t, rec)
	differed := map[string]bool{}

	for _, id := range cond209Cases {
		g, w := got[id], want[id]

		if !slices.EqualFunc(g, w, func(a, b exit175Step) bool { return a.command == b.command }) {
			t.Errorf("%s: the commands are %q, want %q", id, exit175Commands(g), exit175Commands(w))

			continue
		}

		for i := range w {
			// The time is each system's own; the line shows that DCL
			// went on.
			if w[i].command == "SHOW TIME" {
				if len(g[i].out) != 1 {
					t.Errorf("%s, SHOW TIME: %q, want one line", id, g[i].out)
				}

				continue
			}

			gl, wl := cond209Normalize(g[i].out), cond209Normalize(w[i].out)
			if slices.Equal(gl, wl) {
				continue
			}

			differed[id] = true

			if _, known := differences[id]; !known {
				t.Errorf("%s, %s: %s\ngot:\n%s\nwant:\n%s", id, w[i].command, exit175Difference(gl, wl),
					strings.Join(gl, "\n"), strings.Join(wl, "\n"))

				continue
			}

			// A known difference is still an error in the search,
			// reported once, with the exit handler run.
			if strings.HasPrefix(w[i].command, "CD ") {
				text := strings.Join(gl, "\n")
				for _, must := range []string{
					"%SYSTEM-F-ACCVIO, access violation, reason mask=01, virtual address=7F7F7F7F, PC=<system>, PSL=<system>",
					"Improperly handled condition, image exit forced.",
					"EXITHANDLER status 1000000C",
				} {
					if strings.Count(text, must) != 1 {
						t.Errorf("%s, %s: %q isn't there once:\n%s", id, w[i].command, must, text)
					}
				}
			}
		}
	}

	for id, why := range differences {
		if !differed[id] {
			t.Errorf("%s matches VMS now; take it off the differences (%s)", id, why)
		}
	}
}

// cond209Dir is the condition probe's directory.
var cond209Dir = filepath.Join("..", "..", "testdata", "cond209")

// cond209Cases are the probe's cases that are compared, in the script's
// order: all but S00, which builds the programs.
var cond209Cases = []string{"H1", "H2", "H3", "H4", "H5", "H6", "F1", "X1", "X2", "X4", "S01", "S02", "X3", "Z99"}

// Patterns of cond209Normalize.
var (
	// cond209PCPSL is a message's "PC=xxxxxxxx, PSL=xxxxxxxx".
	cond209PCPSL = regexp.MustCompile(`PC=([0-9A-F]{8}), PSL=[0-9A-F]{8}`)

	// cond209Signal is a dump line's signal argument: "Number = v" and
	// "Name   = v" after one tab, and a bare value after two.
	cond209Signal = regexp.MustCompile(`^\t(?:(?:Number|Name) *=|\t) ?([0-9A-F]{8})(?:\t|$)`)

	// cond209Hex is eight hexadecimal digits.
	cond209Hex = regexp.MustCompile(`[0-9A-F]{8}`)
)

// cond209System reports whether pc, eight hexadecimal digits, is an
// address in the system's own code rather than the program's: system
// space, where VMS's dispatcher is, or the top of P1, where govax's
// SYS$SRCHANDLER is. Such an address, and the condition codes in the PSL
// beside it, are each system's own.
func cond209System(pc string) bool {
	v, err := strconv.ParseUint(pc, 16, 32)

	return err == nil && v >= 0x7FFE0000
}

// cond209Normalize rewrites a step's lines so that VMS's and govax's can
// be compared:
//
//   - a message's PC and PSL are written "<system>" when the PC is in
//     the system's own code (cond209System);
//   - the "improperly handled condition" dump keeps its signal
//     arguments, one a line, the PC and PSL treated the same way, and
//     the count of its lines that show the stack, whose contents are
//     each system's own;
//   - the register dump keeps its layout, each value written as
//     "########": the registers a program hasn't loaded hold what each
//     system's image startup left in them.
func cond209Normalize(lines []string) []string {
	var (
		out     []string
		signals []string
		stack   int
		inDump  bool
	)

	// endDump writes the dump's signal arguments and stack line count.
	endDump := func() {
		if n := len(signals); n >= 2 && cond209System(signals[n-2]) {
			signals[n-2], signals[n-1] = "<system>", "<system>"
		}

		for i, v := range signals {
			out = append(out, fmt.Sprintf("signal argument %d: %s", i, v))
		}

		out = append(out, fmt.Sprintf("stack contents: %d lines", stack))
		signals, stack, inDump = nil, 0, false
	}

	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "\tSignal arguments"):
			inDump = true

			out = append(out, "Signal arguments, Stack contents")

		case strings.HasPrefix(line, "\tRegister dump"):
			endDump()

			out = append(out, "Register dump")

		case inDump:
			if m := cond209Signal.FindStringSubmatch(line); m != nil {
				signals = append(signals, m[1])
			}

			stack++

		case strings.HasPrefix(line, "\tR") || strings.HasPrefix(line, "\tAP") || strings.HasPrefix(line, "\tPSL"):
			out = append(out, cond209Hex.ReplaceAllString(strings.TrimSpace(line), "########"))

		default:
			out = append(out, cond209PCPSL.ReplaceAllStringFunc(line, func(m string) string {
				if cond209System(cond209PCPSL.FindStringSubmatch(m)[1]) {
					return "PC=<system>, PSL=<system>"
				}

				return m
			}))
		}
	}

	if inDump {
		endDump()
	}

	return out
}
