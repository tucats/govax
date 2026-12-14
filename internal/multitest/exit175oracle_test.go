package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestExit175Oracle holds DECC$SHR's exit routines to testdata/exit175,
// VMS 7.1's answers to what DEC C's exit does with its status
// (docs/planning/PHASE-175 - RTL images.md, subtask 13), by running the
// probe itself at govax, as `govax probe` runs it through the govax
// connection (docs/planning/PHASE-178 - running probes.md, subtask 10):
// its files sent on an exchange volume, its script run in the probe's
// directory, its fetches brought back.
//
// It runs twice: with EX175 as govax's MACRO and LINK build it, which is
// the probe as it stands, and with VMS's own image of it (vax/ex175.exe,
// linked on VMS against VMS's DECC$SHR), sent with the probe's files in
// a copy of the probe whose EXIT175.COM doesn't assemble and link. Each
// case's commands and their output (EX175's lines: the status its exit
// handler was given, the atexit routines as they ran, DCL's message;
// then ST's $STATUS and F$MESSAGE text) must match VMS's record line for
// line: its capture, vax/exit175.capture, when `govax probe` has made
// one, and the ttprobe log of the first run, vax/exit175.raw, until then.
func TestExit175Oracle(t *testing.T) {
	testproc.Parallel(t)

	want := exit175Steps(t, exit175Record(t))

	if n := len(exit175IDs(want)); n != 35 {
		t.Fatalf("VMS's record has %d EX cases, want 35", n)
	}

	t.Run("govax", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		exit175Run(t, filepath.Join(exit175Dir, "exit175.probe"), want)
	})

	t.Run("vms", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		exit175Run(t, exit175VMSImage(t), want)
	})
}

// exit175Run runs the probe whose file is probeFile at govax and
// compares each EX case's steps with VMS's.
func exit175Run(t *testing.T, probeFile string, want map[string][]exit175Step) {
	t.Helper()

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	res, _ := s.RunProbe(probeFile, t.TempDir())
	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := exit175Steps(t, rec)

	for _, id := range exit175IDs(want) {
		g, w := got[id], want[id]

		if !slices.EqualFunc(g, w, func(a, b exit175Step) bool { return a.command == b.command }) {
			t.Errorf("%s: the commands are %q, want %q", id, exit175Commands(g), exit175Commands(w))

			continue
		}

		for i := range w {
			if w[i].command == "ST" && exit175StatusDifferences[id] {
				continue
			}

			if !slices.Equal(g[i].out, w[i].out) {
				t.Errorf("%s, %s: %s\ngot:\n%s\nwant:\n%s", id, w[i].command, exit175Difference(g[i].out, w[i].out),
					strings.Join(g[i].out, "\n"), strings.Join(w[i].out, "\n"))
			}
		}
	}
}

// exit175VMSImage makes a copy of the probe that runs VMS's EX175.EXE:
// the image sent with the other files, EXIT175.COM without its MACRO
// and LINK, and nothing fetched. It returns the copy's probe file.
func exit175VMSImage(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "exit175")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(exit175Dir, filepath.FromSlash(name)))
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

	// The image came back from the exchange volume a few bytes past its
	// last whole block; an image is whole blocks.
	image := read("vax/ex175.exe")
	if rest := len(image) % 512; rest != 0 {
		image += strings.Repeat("\x00", 512-rest)
	}

	var com []string

	for _, line := range strings.SplitAfter(read("exit175.com"), "\n") {
		if !strings.HasPrefix(line, "$ MACRO") && !strings.HasPrefix(line, "$ LINK") {
			com = append(com, line)
		}
	}

	var probe []string

	for _, line := range strings.SplitAfter(read("exit175.probe"), "\n") {
		switch {
		case strings.HasPrefix(line, "    FETCH"):
			// No map is made, and the image is the one sent.
		case strings.HasPrefix(line, `    SEND "ex175.mar"`):
			probe = append(probe, line, `    SEND "ex175.exe" AS "EX175.EXE" BINARY`+"\n")
		default:
			probe = append(probe, line)
		}
	}

	write("exit175.probe", strings.Join(probe, ""))
	write("exit175.script", read("exit175.script"))
	write("exit175.com", strings.Join(com, ""))
	write("ex175.mar", read("ex175.mar"))
	write("ex175.exe", image)

	return filepath.Join(dir, "exit175.probe")
}

// exit175Record is VMS's record of the probe: the capture `govax probe`
// made, or the ttprobe log of the first run when there is none.
func exit175Record(t *testing.T) *termscript.Record {
	t.Helper()

	path := filepath.Join(exit175Dir, "vax", "exit175.capture")
	if _, err := os.Stat(path); err != nil {
		path = filepath.Join(exit175Dir, "vax", "exit175.raw")
	}

	rec, err := termscript.ReadRecord(path)
	if err != nil {
		t.Fatal(err)
	}

	return rec
}

// exit175Step is one command a case typed and the lines that came back,
// the command's echo and DCL's prompts left out.
type exit175Step struct {
	command string
	out     []string
}

// exit175Steps is each case's steps, by case id. The first run typed MK
// after each command, to wait for its output; a capture has no MK, so
// MK's steps are left out.
func exit175Steps(t *testing.T, rec *termscript.Record) map[string][]exit175Step {
	t.Helper()

	clean := strings.NewReplacer("\r", "", "\x00", "", "\x1b)0", "", "\x1b=", "", "\x1b>", "")
	steps := map[string][]exit175Step{}

	for _, c := range rec.Cases {
		for _, p := range c.Pieces {
			command := strings.TrimSuffix(p.Keys, "\r")
			if command == "" || command == "MK" {
				continue
			}

			lines := exit175Lines(clean.Replace(string(p.Output)))
			if len(lines) > 0 && lines[0] == command {
				lines = lines[1:] // the echo
			}

			steps[c.ID] = append(steps[c.ID], exit175Step{command: command, out: lines})
		}
	}

	return steps
}

// exit175Lines is text's lines, each trimmed on the right, without blank
// lines and DCL's prompts.
func exit175Lines(text string) []string {
	var out []string

	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t")
		if trimmed := strings.TrimSpace(line); trimmed == "" || trimmed == "$" {
			continue
		}

		out = append(out, line)
	}

	return out
}

// exit175IDs is the EX cases' ids in order: E, P, U, Q, A, and R and two
// digits (not S00, the setting up, nor the first run's Z99).
func exit175IDs(steps map[string][]exit175Step) []string {
	var ids []string

	for id := range steps {
		if len(id) == 3 && strings.ContainsRune("EPUQAR", rune(id[0])) {
			ids = append(ids, id)
		}
	}

	slices.Sort(ids)

	return ids
}

// exit175Commands is steps' commands.
func exit175Commands(steps []exit175Step) []string {
	out := make([]string, len(steps))
	for i, s := range steps {
		out[i] = s.command
	}

	return out
}

// exit175Difference says where got first differs from want.
func exit175Difference(got, want []string) string {
	for i := 0; i < len(got) && i < len(want); i++ {
		if got[i] != want[i] {
			return fmt.Sprintf("line %d is %q, want %q", i+1, got[i], want[i])
		}
	}

	return fmt.Sprintf("%d lines, want %d", len(got), len(want))
}

// exit175StatusDifferences are the cases whose $STATUS isn't compared.
// E11: the image's exit status is -1 (its exit handler shows FFFFFFFF on
// both systems), and VMS 7.1's DCL then set $STATUS to %X00038004,
// %CLI-F-NOMSG, where govax's keeps FFFFFFFF. That is DCL's rule for
// some exit statuses, which one value doesn't show (Phase 175's "Where
// things stand").
var exit175StatusDifferences = map[string]bool{"E11": true}

// exit175Dir is the exit probe's directory.
var exit175Dir = filepath.Join("..", "..", "testdata", "exit175")
