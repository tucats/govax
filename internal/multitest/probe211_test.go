package multitest_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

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

	// queues says VMS's queue manager was running, so govax's is
	// started before the probe.
	queues bool

	// skip are the cases that aren't compared: the first and the last,
	// which show the system's name, the time, and the files' sizes.
	skip []string

	// normalize takes out of one command's output what belongs to each
	// system and not to the rule that the case asks about.
	normalize func(id string, lines []string) []string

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

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	if p.queues {
		queues := filepath.Join(t.TempDir(), "qman.json")
		s.C.QueueFile = queues
		s.C.RTL.System.SetQueueFile(queues)
		s.Dispatch("START/QUEUE/MANAGER")
	}

	res, _ := s.RunProbe(filepath.Join(dir, p.name+".probe"), t.TempDir())

	if into := os.Getenv("GOVAX_PROBE211_CAPTURE"); into != "" {
		if err := os.WriteFile(filepath.Join(into, p.name+".capture"), []byte(res.Capture), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	vms, err := termscript.ReadRecord(filepath.Join(dir, "vax", p.name+".capture"))
	if errors.Is(err, fs.ErrNotExist) {
		for _, c := range res.Cases {
			if c.Outcome != termscript.Passed {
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

	want, got := exit175Steps(t, vms), exit175Steps(t, rec)
	differed := map[string]bool{}

	normalize := p.normalize
	if normalize == nil {
		normalize = func(_ string, lines []string) []string { return lines }
	}

	for _, c := range vms.Cases {
		id := c.ID
		if slices.Contains(p.skip, id) {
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
			gl, wl := normalize(id, g[i].out), normalize(id, w[i].out)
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
		if !differed[id] {
			stale = append(stale, id)
		}
	}

	sort.Strings(stale)

	for _, id := range stale {
		t.Errorf("%s matches VMS now; take it off the differences (%s)", id, p.differences[id])
	}
}
