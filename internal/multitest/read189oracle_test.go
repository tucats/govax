package multitest_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestRead189Oracle holds READ/TIME_OUT to testdata/read189, VMS 7.1's
// answers (docs/planning/PHASE-189 - READ time out.md), by running the
// probe itself at govax, as `govax probe` runs it through the govax
// connection, and comparing each case's output with VMS's capture byte
// for byte: the prompts, the echo, the row a timed out read ends, the
// messages, the symbols, the statuses.
//
// Two things are compared otherwise. RTMO.COM's ELAPSED, the hundredths
// of a second its READ took, must be within read189Tolerance of VMS's:
// VMS's limits are counted by a once-a-second timer, so its 1-second
// reads took 0.43 and 0.69 seconds, where govax's take 1.00. And its
// STATUS line is left out: S = $STATUS copies a string symbol, whose
// address VMS's F$FAO("!XL", S) printed (%X7FFEC964 every time;
// DEVIATIONS.md's Phase 116 F$FAO entry); the interactive cases' SHOW
// SYMBOL $STATUS show the statuses. S00 shows the VMS version, which
// govax's isn't, and is left out.
//
// The probe takes over two minutes, most of it the READs' time limits
// and the script's SLEEPs.
func TestRead189Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	want := read189Cases(t, mustReadRecord(t, filepath.Join(read189Dir, "vax", "read189.capture")))
	if len(want) != 17 {
		t.Fatalf("VMS's record has %d cases after S00, want 17", len(want))
	}

	// The probe takes over two minutes, past the usual budget.
	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true, Budget: 5 * time.Minute})

	res, _ := s.RunProbe(filepath.Join(read189Dir, "read189.probe"), t.TempDir())
	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := read189Cases(t, rec)

	for id, w := range want {
		g, ok := got[id]
		if !ok {
			t.Errorf("%s: govax's run has no such case", id)

			continue
		}

		if g.text != w.text {
			t.Errorf("%s differs from VMS's record:\ngot  %q\nwant %q", id, g.text, w.text)
		}

		if len(g.elapsed) != len(w.elapsed) {
			continue // the texts differ too
		}

		for i := range w.elapsed {
			if d := g.elapsed[i] - w.elapsed[i]; d > read189Tolerance || d < -read189Tolerance {
				t.Errorf("%s: a READ took %d hundredths of a second, VMS's %d", id, g.elapsed[i], w.elapsed[i])
			}
		}
	}
}

// read189Dir is the probe's directory.
var read189Dir = filepath.Join("..", "..", "testdata", "read189")

// read189Tolerance is how far, in hundredths of a second, a READ's time
// at govax may be from VMS's: VMS's once-a-second timer ends a limit of
// n seconds up to a second early, and a host running the tests in
// parallel may be late. A whole read's limit, where VMS's is between
// keys, would be 8 seconds off in T06.
const read189Tolerance = 150

// read189Case is a case's output, every step's in order: its text, with
// RTMO.COM's STATUS lines and its ELAPSED values left out, and those
// values.
type read189Case struct {
	text    string
	elapsed []int
}

var (
	read189Status  = regexp.MustCompile(`STATUS=%X[0-9A-F]{8}`)
	read189Elapsed = regexp.MustCompile(`ELAPSED=(-?[0-9]+)`)
)

// read189Cases is each case's output but S00's, by case id.
func read189Cases(t *testing.T, rec *termscript.Record) map[string]read189Case {
	t.Helper()

	cases := map[string]read189Case{}

	for _, c := range rec.Cases {
		if c.ID == "S00" {
			continue
		}

		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		out = read189Status.ReplaceAll(out, []byte("STATUS=*"))

		var rc read189Case

		for _, m := range read189Elapsed.FindAllSubmatch(out, -1) {
			n, err := strconv.Atoi(string(m[1]))
			if err != nil {
				t.Fatal(err)
			}

			rc.elapsed = append(rc.elapsed, n)
		}

		rc.text = read189Elapsed.ReplaceAllString(string(out), "ELAPSED=*")
		cases[c.ID] = rc
	}

	return cases
}

// mustReadRecord reads a capture or ttprobe log as its cases.
func mustReadRecord(t *testing.T, path string) *termscript.Record {
	t.Helper()

	rec, err := termscript.ReadRecord(path)
	if err != nil {
		t.Fatal(fmt.Errorf("VMS's record: %w", err))
	}

	return rec
}
