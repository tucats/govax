package multitest_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
)

// probe211 is one of the probes of Phase 211's second sitting
// (docs/planning/PHASE-211 - deviations round.md, "The review"), as an
// oracle test runs it: the probe at a single-user govax, as `govax
// probe` runs it through the govax connection, and each case's commands
// and their output compared with VMS's capture, line for line.
type probe211 struct {
	// name is the probe's name, its directory in testdata and the name
	// of its files: "fil211".
	name string

	// probe, if set, is the probe's file, for a copy of the probe that
	// a test made elsewhere (one that runs VMS's own images, say). VMS's
	// capture is still testdata's.
	probe string

	// queues says VMS's queue manager was running, so govax's is
	// started before the probe.
	queues bool

	// cases, if set, are the cases that this run runs, as `govax probe
	// --cases` names them ("S00,P01-P04"): a long probe is run in
	// parts, each a subtest in a process of its own, and only the cases
	// that ran are compared. part names the part, for govax's capture.
	// GOVAX_PROBE211_CASES, for a run by hand, takes their place.
	cases, part string

	// dialog says the probe logs out and in at the console, so govax is
	// a multiuser system whose console has VMS's login dialog, and the
	// probe's LOGIN SYSTEM logs in through it.
	dialog bool

	// whole says which cases are compared whole, every byte that the
	// terminal was sent from the case's start to its end, and not a
	// command at a time: a case that types keys and not commands (a
	// login dialog's), whose output no command's step holds. nil for
	// none.
	whole func(id string) bool

	// hostClock runs govax by the host's clock (vax.hardware.clock):
	// for a probe whose program waits on a timer while the script types.
	hostClock bool

	// prepare, if set, makes govax's session the VAX's before the probe
	// runs: what the account and its login there had that a new govax
	// hasn't.
	prepare func(t *testing.T, s *multitest.System)

	// skip are the cases that aren't compared: the first and the last,
	// which show the system's name, the time, and the files' sizes.
	skip []string

	// normalize takes out of one command's output what belongs to each
	// system and not to the rule that the case asks about.
	normalize func(id string, lines []string) []string

	// atVMS, if set, changes one command's output in VMS's record
	// alone, before normalize: for what the VAX's session carried into
	// a case from the cases before it, which govax's does not.
	atVMS func(id string, lines []string) []string

	// differences are the cases whose output is expected to differ from
	// VMS's, each with its reason. The test fails when one of them
	// matches, so the list can't go stale.
	differences map[string]string
}

// run runs the probe at govax and holds it to VMS's capture,
// vax/NAME.capture. Until the author has run the probe at the VAX there
// is no capture: the test then only runs the probe, says which cases
// govax didn't pass, and skips. GOVAX_PROBE211_CAPTURE names a directory
// that receives govax's own capture, NAME.capture, to read beside
// VMS's.
//
// The caller has isolated the test (testproc.Isolate): a probe's run
// changes the process's settings.
func (p probe211) run(t *testing.T) {
	t.Helper()

	dir := filepath.Join("..", "..", "testdata", p.name)

	s := p.system(t)

	if p.queues {
		queues := filepath.Join(t.TempDir(), "qman.json")
		s.C.QueueFile = queues
		s.C.RTL.System.SetQueueFile(queues)
		s.Dispatch("START/QUEUE/MANAGER")
	}

	if p.prepare != nil {
		p.prepare(t, s)
	}

	sel := termscript.Selection{Cases: p.cases}
	if by := os.Getenv("GOVAX_PROBE211_CASES"); by != "" {
		sel.Cases = by
	}

	probe := filepath.Join(dir, p.name+".probe")
	if p.probe != "" {
		probe = p.probe
	}

	res, _ := s.RunProbeSelectingWith(probe, t.TempDir(), p.connection(t), sel)

	if into := os.Getenv("GOVAX_PROBE211_CAPTURE"); into != "" {
		name := p.name
		if p.part != "" {
			name += "-" + p.part
		}

		if err := os.WriteFile(filepath.Join(into, name+".capture"), []byte(res.Capture), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// The cases that this run left out are another part's.
	ran := map[string]bool{}

	for _, c := range res.Cases {
		if c.Outcome != termscript.Skipped && c.Outcome != termscript.NotRun {
			ran[c.ID] = true
		}
	}

	vms, err := p.vmsRecord(dir)
	if errors.Is(err, fs.ErrNotExist) {
		for _, c := range res.Cases {
			if c.Outcome != termscript.Passed && (sel.Cases == "" || c.Outcome != termscript.Skipped) {
				t.Logf("%s at govax: %v", c.ID, c.Outcome)
			}
		}

		for _, f := range res.Failures {
			t.Logf("failure: %v", f)
		}

		t.Skipf("testdata/%s has no capture of VMS's yet: the probe ran at govax only", p.name)
	}

	if err != nil {
		t.Fatal(err)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := exit175Steps(t, rec)
	want := map[string][]exit175Step{}
	gotWhole, wantWhole := probe211Whole(rec), map[string][]string{}

	// A case that was run at VMS more than once is the last run's.
	var ids []string

	for _, part := range vms {
		probe211AtVMS(part)

		steps := exit175Steps(t, part)

		for _, c := range part.Cases {
			if _, seen := want[c.ID]; !seen {
				ids = append(ids, c.ID)
			}

			want[c.ID] = steps[c.ID]
		}

		maps.Copy(wantWhole, probe211Whole(part))
	}

	differed := map[string]bool{}

	normalize := p.normalize
	if normalize == nil {
		normalize = func(_ string, lines []string) []string { return lines }
	}

	for _, id := range ids {
		if slices.Contains(p.skip, id) || (sel.Cases != "" && !ran[id]) {
			continue
		}

		if p.whole != nil && p.whole(id) {
			gl, wl := normalize(id, gotWhole[id]), normalize(id, wantWhole[id])
			if !slices.Equal(gl, wl) {
				differed[id] = true

				if _, known := p.differences[id]; !known {
					t.Errorf("%s, the whole case: %s\ngot:\n%q\nwant:\n%q", id, exit175Difference(gl, wl), gl, wl)
				}
			}

			continue
		}

		g, w := got[id], want[id]

		if !slices.EqualFunc(g, w, func(a, b exit175Step) bool { return a.command == b.command }) {
			differed[id] = true

			if _, known := p.differences[id]; !known {
				t.Errorf("%s: the commands are %q, want %q", id, exit175Commands(g), exit175Commands(w))
			}

			continue
		}

		for i := range w {
			theirs := w[i].out
			if p.atVMS != nil {
				theirs = p.atVMS(id, slices.Clone(theirs))
			}

			gl, wl := normalize(id, g[i].out), normalize(id, theirs)
			if slices.Equal(gl, wl) {
				continue
			}

			differed[id] = true

			if _, known := p.differences[id]; !known {
				t.Errorf("%s, %s: %s\ngot:\n%s\nwant:\n%s", id, w[i].command, exit175Difference(gl, wl),
					strings.Join(gl, "\n"), strings.Join(wl, "\n"))
			}
		}
	}

	var stale []string

	for id := range p.differences {
		if !differed[id] && (sel.Cases == "" || ran[id]) {
			stale = append(stale, id)
		}
	}

	sort.Strings(stale)

	for _, id := range stale {
		t.Errorf("%s matches VMS now; take it off the differences (%s)", id, p.differences[id])
	}
}

// probe211Whole is each case's whole output, by case id: every byte
// that the terminal was sent during the case, as lines. A line keeps
// its carriage returns and backspaces but the ones at its end, and
// lines of nothing else are left out.
func probe211Whole(rec *termscript.Record) map[string][]string {
	whole := map[string][]string{}

	for _, c := range rec.Cases {
		var all []byte

		for _, p := range c.Pieces {
			all = append(all, p.Output...)
		}

		var lines []string

		for _, line := range strings.Split(string(all), "\n") {
			if line = strings.TrimRight(line, " \t\r"); line != "" {
				lines = append(lines, line)
			}
		}

		whole[c.ID] = lines
	}

	return whole
}

// vmsRecord is VMS's capture of the probe, in the order of its runs. A
// probe whose run at the VAX was cut short, and whose remaining cases
// were then run on their own (`govax probe --case`), has a capture for
// each run: vax/NAME-1.capture, NAME-2.capture, and so on, and then
// vax/NAME.capture, the name that `govax probe` writes, which is the
// last run's. With no capture at all the error is fs.ErrNotExist.
func (p probe211) vmsRecord(dir string) ([]*termscript.Record, error) {
	names, err := filepath.Glob(filepath.Join(dir, "vax", p.name+"-[0-9]*.capture"))
	if err != nil {
		return nil, err
	}

	sort.Strings(names)

	last := filepath.Join(dir, "vax", p.name+".capture")
	if _, err := os.Stat(last); err == nil {
		names = append(names, last)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	if len(names) == 0 {
		return nil, fs.ErrNotExist
	}

	var parts []*termscript.Record

	for _, name := range names {
		rec, err := termscript.ReadRecord(name)
		if err != nil {
			return nil, err
		}

		parts = append(parts, rec)
	}

	return parts, nil
}

// probe211SystemPassword is SYSTEM's password in a probe's multiuser
// system, made up for the tests.
const probe211SystemPassword = "SECRET211"

// connection is the connection that the probe runs through: the
// library's govax connection, and for a probe that logs out and in, the
// same without its LOGGED IN, so that the probe's LOGIN and LOGOUT go
// through VMS's dialogs at the console, as they do at the VAX.
func (p probe211) connection(t *testing.T) *termscript.ConnectionFile {
	t.Helper()

	cf, ok := termscript.LibraryConnection("govax")
	if !ok {
		t.Fatal("the script library has no govax connection")
	}

	if !p.dialog {
		return cf
	}

	// A connection is named as its file is.
	const (
		loggedIn = "    LOGGED IN\n"
		named    = "CONNECTION govax\n"
	)

	if !strings.Contains(cf.Src, loggedIn) || !strings.Contains(cf.Src, named) {
		t.Fatal("the library's govax connection isn't as the test reads it: its name, or its LOGGED IN line")
	}

	src := strings.Replace(cf.Src, loggedIn, "", 1)
	src = strings.Replace(src, named, "CONNECTION govaxdialog\n", 1)

	return &termscript.ConnectionFile{Name: "govaxdialog.connection", Src: src}
}

// system is the govax that the probe runs at: single-user, or, for a
// probe that logs out and in, a multiuser one whose console has VMS's
// login dialog, no one logged in, and SYSTEM's password ready for the
// probe's LOGIN.
func (p probe211) system(t *testing.T) *multitest.System {
	t.Helper()

	// A probe's waits are host time: a job's printing, a time limit.
	const budget = 30 * time.Minute

	// The host's clock, as `govax probe` runs, for a probe whose
	// program waits on a timer while the script types: the quantum
	// clock would skip to the timer while the system is idle, before
	// the script's keys came.
	var settings map[string]string
	if p.hostClock {
		settings = map[string]string{"vax.hardware.clock": "true"}
	}

	if !p.dialog {
		return multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true, Budget: budget, Settings: settings})
	}

	s := multitest.New(t, multitest.Options{
		System: true, ConsoleDialog: true, SystemVolume: true, Budget: budget, Settings: settings,
	})

	s.SetPassword("SYSTEM", probe211SystemPassword)
	s.ProbePasswords = passwordMap{"SYSTEM": probe211SystemPassword}

	return s
}

// probe211AtVMS takes out of a record of the VAX what was typed to the
// simulator: a case that loads or unloads a disk stops simh, types its
// commands at "sim> ", and continues (the simh connection's DISK_LOAD
// and DISK_UNLOAD), where govax changes the drive out of band and types
// nothing. The simulator's own lines, "Simulation stopped, PC:" to its
// prompt, go too.
func probe211AtVMS(rec *termscript.Record) {
	const stopped = "Simulation stopped, PC:"

	for _, c := range rec.Cases {
		var (
			kept      []termscript.RecordPiece
			simulator bool // the next keys were typed at simh's prompt
		)

		for _, piece := range c.Pieces {
			prompted := strings.HasSuffix(strings.TrimRight(string(piece.Output), " "), "sim>")

			if simulator {
				simulator = prompted

				continue
			}

			if at := strings.LastIndex(string(piece.Output), stopped); at >= 0 && prompted {
				piece.Output = piece.Output[:at]
				simulator = true

				if piece.Keys == "" && strings.TrimSpace(string(piece.Output)) == "" {
					continue
				}
			}

			kept = append(kept, piece)
		}

		c.Pieces = kept
	}
}
