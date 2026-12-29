package multitest_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestMar211Oracle holds the MACRO command to testdata/mar211, VMS 7.1's
// answers about ten small MACRO-32 sources (docs/planning/PHASE-211 -
// deviations round.md, subtask 13). It runs the probe itself at govax, as
// `govax probe` runs it through the govax connection: each fixture
// assembled with a listing and an object, MACRO's status shown, and the
// object analyzed.
//
// Each case's commands and what they showed must match VMS's capture,
// vax/mar211.capture, line for line. What is compared here is the
// terminal: the lines with errors that MACRO shows as its listing does,
// their messages, the summary that follows them, and each status. The
// objects and the listings themselves are held to VMS's, record for
// record and line for line, by the assembler's own tests
// (internal/asm's TestMar211Objects and TestMar211Listings).
func TestMar211Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	vms, err := termscript.ReadRecord(filepath.Join(mar211Dir, "vax", "mar211.capture"))
	if err != nil {
		t.Fatal(err)
	}

	want := exit175Steps(t, vms)

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	res, _ := s.RunProbe(filepath.Join(mar211Dir, "mar211.probe"), t.TempDir())
	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := exit175Steps(t, rec)

	for _, id := range mar211Cases {
		g, w := got[id], want[id]

		if len(w) == 0 {
			t.Fatalf("VMS's record has no case %s", id)
		}

		if !slices.EqualFunc(g, w, func(a, b exit175Step) bool { return a.command == b.command }) {
			t.Errorf("%s: the commands are %q, want %q", id, exit175Commands(g), exit175Commands(w))

			continue
		}

		for i := range w {
			if slices.Equal(g[i].out, w[i].out) {
				continue
			}

			t.Errorf("%s, %s: %s\ngot:\n%s\nwant:\n%s", id, w[i].command, exit175Difference(g[i].out, w[i].out),
				strings.Join(g[i].out, "\n"), strings.Join(w[i].out, "\n"))
		}
	}
}

// mar211Dir is the MACRO fixtures probe's directory.
var mar211Dir = filepath.Join("..", "..", "testdata", "mar211")

// mar211Cases are the probe's cases that are compared, one for each
// fixture: all but S00, which shows the system and its default
// directory, and Z99, which lists the files that were made with their
// sizes, each system's own.
var mar211Cases = []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"}
