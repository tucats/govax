package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// mode210Dir is Phase 210's mode probe: what a user-mode program sees of
// the way VMS keeps DCL apart from the image that DCL runs.
const mode210Dir = "../../testdata/mode210"

// TestMode210Oracle holds govax to testdata/mode210, VMS 7.1's answers
// to what a user-mode program sees of its command interpreter
// (docs/planning/PHASE-210 - DCL in supervisor mode.md, subtasks 2 and
// 10): an image's PSL, arguments, and stack when it starts, the T bit
// from one image to the next, $ADJSTK, exit handlers, CHMU and CHMS,
// Ctrl/Y at an image with its ASTs disabled or with no stack, EXIT and
// STOP at the Ctrl/Y prompt, and what user mode may do to the supervisor
// stack's pages.
//
// The probe itself runs at govax, as `govax probe` runs it through the
// govax connection: MD210 assembled and linked there, and every case's
// image run. Each case's output must then match VMS's capture,
// vax/mode210.capture, line for line, but for the differences that
// mode210Differences lists with their reasons. A listed difference that
// no longer differs fails the test: the list is what is left to do, or
// to decide.
//
// It runs four times: at a single-user govax, where the probe runs in
// process 1 at the console's own DCL, and at a multiuser one, where it
// runs in the console's session, a process whose DCL runs from its stub;
// each with paging off and on. The answers are the same in all four.
// A fifth run is of VMS's own image of MD210 (vax/md210.exe, which VMS's
// LINK made against VMS's libraries), sent with the probe's files in a
// copy of the probe whose MODE210.COM doesn't assemble and link it.
//
// GOVAX_MODE210_CAPTURE names a host file to write govax's capture to
// (the run's name is added to it), to read it beside VMS's.
func TestMode210Oracle(t *testing.T) {
	testproc.Parallel(t)

	rec, err := termscript.ReadRecord(filepath.Join(mode210Dir, "vax", "mode210.capture"))
	if err != nil {
		t.Fatal(err)
	}

	want := mode210Cases(rec)

	if n := len(mode210IDs(rec)); n != 24 {
		t.Fatalf("VMS's record has %d cases after S00, want 24", n)
	}

	paging := map[string]string{"vax.sysgen.paging.enable": "true"}

	for _, run := range []struct {
		name     string
		system   bool
		vms      bool
		settings map[string]string
	}{
		{"fixed", false, false, nil},
		{"paging", false, false, paging},
		{"system", true, false, nil},
		{"system-paging", true, false, paging},
		{"vms", true, true, paging},
	} {
		t.Run(run.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			probe := filepath.Join(mode210Dir, "mode210.probe")
			if run.vms {
				probe = mode210VMSImage(t)
			}

			mode210Run(t, run.name, probe, run.system, run.settings, mode210IDs(rec), want)
		})
	}
}

// mode210VMSImage makes a copy of the probe that runs VMS's MD210.EXE:
// the image sent with the other files, MODE210.COM without MD210's
// MACRO and LINK, and nothing fetched. It returns the copy's probe file.
func mode210VMSImage(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "mode210")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(mode210Dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}

		return string(data)
	}

	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// An image is whole blocks, and one that came back from an exchange
	// volume may end a few bytes past its last whole block.
	image := read("vax/md210.exe")
	if rest := len(image) % 512; rest != 0 {
		image += strings.Repeat("\x00", 512-rest)
	}

	var com []string

	for _, line := range strings.SplitAfter(read("mode210.com"), "\n") {
		if !strings.Contains(line, "MD210.OBJ") {
			com = append(com, line)
		}
	}

	var probe []string

	for _, line := range strings.SplitAfter(read("mode210.probe"), "\n") {
		switch {
		case strings.HasPrefix(line, "    FETCH"):
			// No map is made, and the image is the one sent.
		case strings.HasPrefix(line, `    SEND "md210.mar"`):
			probe = append(probe, line, `    SEND "md210.exe" AS "MD210.EXE" BINARY`+"\n")
		default:
			probe = append(probe, line)
		}
	}

	write("mode210.probe", strings.Join(probe, ""))
	write("mode210.script", read("mode210.script"))
	write("mode210.com", strings.Join(com, ""))
	write("md210.mar", read("md210.mar"))
	write("mp210.mar", read("mp210.mar"))
	write("md210.exe", image)

	return filepath.Join(dir, "mode210.probe")
}

// mode210Run is one run of TestMode210Oracle, of the probe whose file is
// probe, at a govax with settings: a single-user one, or with system a
// multiuser one.
func mode210Run(t *testing.T, name, probe string, system bool, settings map[string]string, ids []string, want map[string][]string) {
	t.Helper()

	opts := multitest.Options{DrivenConsole: true, SystemVolume: true, Settings: settings}
	if system {
		opts = multitest.Options{System: true, ConsoleDialog: true, SystemVolume: true, Settings: settings}
	}

	s := multitest.New(t, opts)

	if system {
		s.SetPassword("SYSTEM", "SECRET210")

		if res := s.Console().RunScript("LOGIN SYSTEM\n", passwordMap{"SYSTEM": "SECRET210"}); len(res.Failures) > 0 {
			t.Fatalf("LOGIN SYSTEM: %v\n%s", res.Failures, s.Console().Text())
		}
	}

	res, _ := s.RunProbe(probe, t.TempDir())

	if path := os.Getenv("GOVAX_MODE210_CAPTURE"); path != "" {
		if err := os.WriteFile(path+"."+name, []byte(res.Capture), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := mode210Cases(rec)
	used := map[int]bool{}

	for _, id := range ids {
		g, w := got[id], want[id]

		if g == nil {
			t.Errorf("%s: govax's capture has no such case", id)

			continue
		}

		// A case that differs as a whole.
		if reason, whole := mode210WholeCases[id]; whole {
			if strings.Join(g, "\n") == strings.Join(w, "\n") {
				t.Errorf("%s no longer differs from VMS's record; it is listed as differing: %s", id, reason)
			}

			continue
		}

		// VMS's lines as govax should have them: each listed difference
		// applied.
		type line struct {
			text, vms string
			entry     int // the difference that changed it, or -1
		}

		var expect []line

		for _, text := range w {
			l := line{text: text, vms: text, entry: -1}
			drop := false

			for i, d := range mode210Differences {
				if (d.id == "" || d.id == id) && d.vms.MatchString(text) {
					l.entry = i

					if d.govax == "" {
						drop = true
					} else {
						l.text = d.vms.ReplaceAllString(text, d.govax)
					}

					break
				}
			}

			if drop {
				used[l.entry] = true

				continue
			}

			expect = append(expect, l)
		}

		if len(g) != len(expect) {
			texts := make([]string, len(expect))
			for i, l := range expect {
				texts[i] = l.text
			}

			t.Errorf("%s: %s\ngot:\n%s\nVMS's:\n%s", id, mode210Differs(g, texts), strings.Join(g, "\n"), strings.Join(w, "\n"))

			continue
		}

		for i, l := range expect {
			switch {
			case g[i] == l.text:
				if l.entry >= 0 {
					used[l.entry] = true
				}

			case l.entry >= 0 && g[i] == l.vms:
				t.Errorf("%s, line %d, %q, is VMS's now; it is listed as differing: %s", id, i+1, g[i], mode210Differences[l.entry].reason)

			default:
				t.Errorf("%s, line %d: %q, want %q\ngot:\n%s\nVMS's:\n%s", id, i+1, g[i], l.text, strings.Join(g, "\n"), strings.Join(w, "\n"))
			}
		}
	}

	// Every listed difference was met in some case.
	for i, d := range mode210Differences {
		if !used[i] {
			t.Errorf("the listed difference %q (%s) was met in no case", d.vms, d.reason)
		}
	}

	if t.Failed() {
		t.Logf("the capture:\n%s", res.Capture)
	}
}

// A mode210Difference is one way in which a line of govax's differs
// from VMS's, for a reason: a line of VMS's that matches vms is, at
// govax, that line with the match replaced by govax (which may name the
// expression's groups), or, when govax is "", no line at all. id is the
// case it belongs to, or "" for every case.
type mode210Difference struct {
	id     string
	vms    *regexp.Regexp
	govax  string
	reason string
}

// mode210Differences are the differences from VMS's record that are
// expected, each with its reason (DEVIATIONS.md's Phase 210 entry has
// them too).
var mode210Differences = []mode210Difference{
	{
		"", regexp.MustCompile(`^ENTRY FRAMES 2 LAST 00000000$`), "ENTRY FRAMES 1 LAST 00000000",
		"VMS calls an image from two frames, the image activator's own call beneath the one that calls " +
			"the image's transfer address; govax's driver is one procedure, so the image finds one frame " +
			"above its own. The chain ends with a saved FP of 0 on both.",
	},
	{
		"T1", regexp.MustCompile(`^TBITS 7$`), "TBITS 2",
		"an image that exits with the T bit set takes 7 trace traps on VMS before its exit handlers run " +
			"untraced, and 2 at govax, whose $EXIT is one instruction that clears the bit. Which " +
			"instruction of VMS's $EXIT clears it, the probe doesn't show.",
	},
	{
		"", regexp.MustCompile(`^(.*ASTEN \d+ ASTCNT) 48$`), "$1 49",
		"VMS's DCL has two ASTs outstanding against the process's AST limit of 50 while it reads commands, " +
			"one for each control key that the session had enabled, Ctrl/T and Ctrl/Y. govax's session, as a " +
			"new login's, has Ctrl/Y alone, and its DCL holds one (corevms's quotastanding.go).",
	},
	{
		"P1", regexp.MustCompile(`^STACKS kernel end `), "",
		"MP210, which reads the stacks' first pointers at CTL$AL_STACK, is built only where the system " +
			"has a symbol table to link with. govax has none, so the case shows no line.",
	},
	{
		"P1", regexp.MustCompile(`^STATUS %X00000001 %SYSTEM-S-NORMAL, (.*)$`), "STATUS %X00010001 %RMS-S-NORMAL, $1",
		"with no MP210 to run, $STATUS is still what the command before left, the RMS$_NORMAL of S00's " +
			"WRITE, where VMS shows MP210's exit status. (VMS shows that same %X00010001 after a WRITE " +
			"in Y3.)",
	},
}

// mode210WholeCases are the cases whose output differs from VMS's as a
// whole, with the reason.
var mode210WholeCases = map[string]string{
	"X5": "$EXIT with a stack pointer that names no memory. VMS reports an access violation in $EXIT itself, " +
		"then an opcode fault at an address on the user stack, and the exit handler runs with that status: " +
		"two failures that depend on what the stack held. govax ends the image with the access violation's " +
		"status, no message, and no exit handler called.",
}

// mode210IDs is the record's cases in order, but for S00, which sets
// up: its lines are the system's version and node name and a directory
// listing with the sizes of each system's own files.
func mode210IDs(rec *termscript.Record) []string {
	var ids []string

	for _, c := range rec.Cases {
		if c.ID != "S00" {
			ids = append(ids, c.ID)
		}
	}

	return ids
}

// The parts of a line that differ from run to run, or with the
// addresses at which each system keeps its stacks, and say nothing of
// the case.
var (
	// mode210Time is SHOW TIME's answer.
	mode210Time = regexp.MustCompile(`^ {2,3}\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d$`)

	// mode210Stack is the "Stack contents" column of a condition's dump,
	// which is the last field of its line.
	mode210Stack = regexp.MustCompile(`\t+ [0-9A-F]{8}$`)

	// mode210Register is a register of the dump, but for the PC, which
	// is the image's own address and the same on both systems.
	mode210Register = regexp.MustCompile(`(R\d+|AP|FP|SP) ?= [0-9A-F]{8}`)

	// mode210Controls are the terminal's control sequences in the
	// output: the keypad and character set that VMS's utilities set,
	// and the reverse video of DCL's "Interrupt".
	mode210Controls = regexp.MustCompile(`\x1b(?:\[[0-9;?]*[A-Za-z]|\)0|[=>78])`)
)

// mode210Cases is each case's output as lines, by case id: what the
// terminal received (Record.Settled, so that keys typed ahead count
// with their case), without control sequences, blank lines, and the
// prompts that stand alone, and with the parts that say nothing of the
// case made alike: SHOW TIME's answer, and in a condition's dump the
// stack's contents and the registers.
func mode210Cases(rec *termscript.Record) map[string][]string {
	clean := strings.NewReplacer("\r", "", "\x00", "", "\x07", "")
	out := map[string][]string{}

	for id, text := range rec.Settled() {
		var lines []string

		// Which part of a condition's dump a line is in.
		const (
			outside = iota
			stack
			registers
		)

		part := outside

		for _, line := range strings.Split(clean.Replace(mode210Controls.ReplaceAllString(string(text), "")), "\n") {
			line = strings.TrimRight(line, " ")

			if trimmed := strings.TrimSpace(line); trimmed == "" || trimmed == "$" {
				continue
			}

			switch {
			case !strings.HasPrefix(line, "\t"):
				part = outside
			case strings.Contains(line, "Signal arguments"):
				part = stack
			case strings.Contains(line, "Register dump"):
				part = registers
			case part == stack:
				line = mode210Stack.ReplaceAllString(line, " <stack>")
			case part == registers:
				line = mode210Register.ReplaceAllString(line, "$1 = <register>")
			}

			if mode210Time.MatchString(line) {
				line = "<time>"
			}

			lines = append(lines, line)
		}

		out[id] = lines
	}

	return out
}

// mode210Differs says where got first differs from want, for a message.
func mode210Differs(got, want []string) string {
	for i := 0; i < len(got) && i < len(want); i++ {
		if got[i] != want[i] {
			return fmt.Sprintf("line %d is %q, want %q", i+1, got[i], want[i])
		}
	}

	return fmt.Sprintf("%d lines, want %d", len(got), len(want))
}
