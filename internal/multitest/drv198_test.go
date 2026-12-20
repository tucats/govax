package multitest_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// drv198Dir is the probe's directory.
var drv198Dir = filepath.Join("..", "..", "testdata", "drv198")

// drv198Capture says which of VMS's captures holds a case: the third
// run's (vax/drv198b.capture, run with --from O01) the cases from O01
// on, whose groups are O, T, E, Y, Z, and Q; the second run's
// (vax/drv198.capture) the cases before them (testdata/drv198/README.md).
func drv198Capture(id string) string {
	if strings.ContainsAny(id[:1], "OTEYZQ") {
		return "drv198b.capture"
	}

	return "drv198.capture"
}

// drv198Differ are the cases govax doesn't yet run as VMS 7.1 did, each
// with the reason. The oracle checks the list for stale entries: a case
// listed here that matches is an error, so that the list shrinks as
// govax is brought to VMS.
var drv198Differ = map[string]string{
	// VMS 7.1's MOUNT/FOREIGN of an empty drive waited for a reel and
	// went on when one was loaded; govax's refuses it at once with
	// MEDOFL, as an empty disk drive's mount is refused (Decision 9,
	// the author's to settle).
	"Y02": "MOUNT/FOREIGN of an empty drive refused, not waiting for a reel (Decision 9)",
}

// TestDRV198Oracle holds govax's magnetic tape driver, and MOUNT/FOREIGN
// and DISMOUNT of a tape, to testdata/drv198, VMS 7.1's on simh
// (docs/planning/PHASE-198 - magtape driver.md, subtask 8). It runs the
// whole probe at govax, a multiuser system named as the VAX was, and
// compares each case but S00 (each system's own setup) with VMS's
// capture after drv198Masks, and the reels govax wrote with VMS's, byte
// for byte.
//
// With DRV198_DUMP naming a file, govax's capture is written there.
func TestDRV198Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, ConsoleDialog: true, SystemVolume: true})
	s.C.RTL.System.NodeName = "SIMVAX"
	s.C.RTL.System.HostName = ""

	s.SetPassword("SYSTEM", "SECRET198")

	if res := s.Console().RunScript("LOGIN SYSTEM\n", passwordMap{"SYSTEM": "SECRET198"}); len(res.Failures) > 0 {
		t.Fatalf("LOGIN SYSTEM: %v\n%s", res.Failures, s.Console().Text())
	}

	fetched := t.TempDir()
	res, _ := s.RunProbeSelecting(filepath.Join(drv198Dir, "drv198.probe"), fetched, termscript.Selection{})

	if dump := os.Getenv("DRV198_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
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

	got := drv198Cases(rec)
	want := map[string]map[string]string{}

	for _, name := range []string{"drv198.capture", "drv198b.capture"} {
		want[name] = drv198Cases(mustReadRecord(t, filepath.Join(drv198Dir, "vax", name)))
	}

	ids := make([]string, 0, len(got))
	for id := range got {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	for _, id := range ids {
		if id == "S00" {
			continue
		}

		w, ok := want[drv198Capture(id)][id]
		if !ok {
			t.Errorf("%s: VMS's %s has no such case", id, drv198Capture(id))

			continue
		}

		reason, listed := drv198Differ[id]

		switch {
		case got[id] == w && listed:
			t.Errorf("%s matches VMS's record now: take it out of drv198Differ (%s)", id, reason)
		case got[id] != w && !listed:
			t.Errorf("%s differs from VMS's record:\n%s", id, lineDiff(w, got[id]))
		}
	}

	// The reels VMS wrote, byte for byte.
	for _, reel := range []string{"scratch.tap", "erase.tap", "short.tap"} {
		w, err := os.ReadFile(filepath.Join(drv198Dir, "vax", reel))
		if err != nil {
			t.Fatal(err)
		}

		g, err := os.ReadFile(filepath.Join(fetched, "vax", reel))
		if err != nil {
			t.Errorf("%s: %v", reel, err)

			continue
		}

		if !bytes.Equal(g, w) {
			t.Errorf("%s: govax's reel (%d bytes) differs from VMS's (%d bytes)", reel, len(g), len(w))
		}
	}
}

// drv198Masks even out what can't read the same on two systems, in
// order.
var drv198Masks = []struct {
	re   *regexp.Regexp
	with string
}{
	// Process IDs: F$GETDVI's PID, SHOW DEVICE/FULL's owner process ID,
	// and RUN/DETACHED's message.
	{regexp.MustCompile(`#  PID = (?:%X)?[0-9A-F]{8}`), "#  PID = pid"},
	{regexp.MustCompile(`(Owner process ID +)[0-9A-F]{8}`), "${1}pid....."},
	{regexp.MustCompile(`(created process is )[0-9A-F]{8}`), "${1}pid....."},
	// SHOW TIME's answer (the Y cases).
	{regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d(\.\d\d)?`), "dd-MMM-yyyy hh:mm:ss"},
	// Carriage returns, as tp197's oracle drops them.
	{regexp.MustCompile(`\r`), ""},
	// A job's logical name table, named for an address of the system's.
	{regexp.MustCompile(`LNM\$JOB_[0-9A-F]{8}`), "LNM$JOB_........"},
	// The $STATUS another job's DISMOUNT left (G03): VMS 7.1's was
	// %X7FFEC964, an address in the process's P1 space, not a condition
	// value, though F$MESSAGE still found DEVNOTMOUNT's text for it,
	// which the next line compares; govax's is DEVNOTMOUNT's own.
	{regexp.MustCompile(`DISMOUNT status %X[0-9A-F]{8}`), "DISMOUNT status %X........"},
	// The operator's loading of a reel in an empty drive (the Y cases),
	// which each connection does its own way: simh's console, stopped
	// for an ATTACH, and govax's SYSMAN at the session's terminal.
	{regexp.MustCompile(`\nSimulation stopped, PC: [^\n]*\nsim> ATTACH TQ\d [^\n]*\n%SIM-INFO: [^\n]*\nsim> CONTINUE\n`),
		"(a reel loaded)\n"},
	{regexp.MustCompile(`MCR SYSMAN CONTAINER ATTACH (?s:.*?)attached to _[^\n]*\n\n\x00\$ `), "(a reel loaded)\n"},
}

// drv198SenseFailed finds a SENSEMODE or SENSECHAR that failed and the
// buffer line after it: VMS writes the buffer even then, with what was
// in the driver's packet (a system address among it), which govax can't
// reproduce and which tells nothing.
var drv198SenseFailed = regexp.MustCompile(`(?m)^((?:DRV> )?SENSE(?:MODE|CHAR) \d+\nR0=%X[0-9A-F]{8} IOSB=%X[0-9A-F]{3}[02468ACE] .*\n  BUF=).*$`)

// drv198Cases is each case's output, by case id, with drv198Masks
// applied.
func drv198Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		text := string(out)
		for _, m := range drv198Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = drv198SenseFailed.ReplaceAllString(text, "${1}(a failed sense's buffer)")
	}

	return cases
}

// lineDiff shows two texts' lines side by side from the first that
// differs, for a test's message: up to 12 pairs.
func lineDiff(want, got string) string {
	w := strings.Split(want, "\n")
	g := strings.Split(got, "\n")

	first := 0
	for first < len(w) && first < len(g) && w[first] == g[first] {
		first++
	}

	var b strings.Builder

	for i := first; i < first+12 && (i < len(w) || i < len(g)); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}

		if i < len(g) {
			gl = g[i]
		}

		mark := " "
		if wl != gl {
			mark = "*"
		}

		b.WriteString(mark + " VMS   " + wl + "\n" + mark + " govax " + gl + "\n")
	}

	return b.String()
}
