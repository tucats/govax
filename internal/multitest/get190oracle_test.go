package multitest_test

import (
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestGet190Oracle holds RMS's $GET of a terminal to testdata/get190,
// VMS 7.1's answers (docs/planning/PHASE-190 - terminal GET.md), by
// running the probe itself at govax, as `govax probe` runs it through the
// govax connection, and comparing each case's output with VMS's capture
// byte for byte: the prompts, the echo, the rows, and GT190's lines,
// RAB$L_STS, RAB$W_RSZ, RAB$L_STV, and the buffer's bytes.
//
// GT190's T=, the hundredths of a second a $GET took, must be within
// get190Tolerance of VMS's (VMS's limits are counted by a once-a-second
// timer). S00 shows the VMS version, which govax's isn't, and is left
// out. SHOW TERMINAL's characteristics (G21) are the simh VAX's console's
// own setup (OPA0: at 300 baud, no HOSTSYNC), as edt166's S01 has them:
// they are left out, but for the command. G18 leaves C, DELETE, D, and
// Return typed ahead for DCL, and what DCL writes for them comes in
// G19's time at VMS and in G18's, G19's, or between the two at govax,
// as the host's load has it: each case is compared with what it owes
// counted with it (termscript's Record.Settled).
// get190Pending lists the cases govax can't run yet, each checked to
// still differ.
//
// The probe takes about three minutes, most of it the $GETs' time
// limits, the script's SLEEPs, and the waits FINISH gives a read that
// may still be waiting.
func TestGet190Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	want := get190Cases(t, mustReadRecord(t, filepath.Join(get190Dir, "vax", "get190.capture")))
	if len(want) != 28 {
		t.Fatalf("VMS's record has %d cases after S00, want 28", len(want))
	}

	// The host's clock, as `govax probe` runs: GT190's option A waits 3
	// seconds with $SETIMR, which the quantum clock would skip to while
	// the system is idle, before the script's keys come.
	s := multitest.New(t, multitest.Options{
		DrivenConsole: true, SystemVolume: true, Budget: 8 * time.Minute,
		Settings: map[string]string{"vax.hardware.clock": "true"},
	})

	res, _ := s.RunProbe(filepath.Join(get190Dir, "get190.probe"), t.TempDir())
	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := get190Cases(t, rec)

	for id, why := range get190Pending {
		if got[id].text == want[id].text {
			t.Errorf("%s is listed as pending (%s), but matches VMS's record", id, why)
		}

		delete(got, id)
		delete(want, id)
	}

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
			if d := g.elapsed[i] - w.elapsed[i]; d > get190Tolerance || d < -get190Tolerance {
				t.Errorf("%s: a $GET took %d hundredths of a second, VMS's %d", id, g.elapsed[i], w.elapsed[i])
			}
		}
	}
}

// get190Dir is the probe's directory.
var get190Dir = filepath.Join("..", "..", "testdata", "get190")

// get190Tolerance is how far, in hundredths of a second, a $GET's time
// at govax may be from VMS's: VMS's once-a-second timer ends a limit of
// n seconds up to a second early (G08's 3 seconds took 2.46), and a host
// running the tests in parallel may be late.
const get190Tolerance = 150

// get190Pending is the cases govax can't run yet, and why: none since
// govax has $TRMDEF (S01, Phase 190's subtask 5).
var get190Pending = map[string]string{}

// get190Elapsed is GT190's time field; get190Terminal SHOW TERMINAL's
// output, up to DCL's next prompt.
var (
	get190Elapsed  = regexp.MustCompile(`T=([0-9]+)`)
	get190Terminal = regexp.MustCompile(`(?s)(SHOW TERMINAL\r\n).*?(\r\x00\$ )`)
)

// get190Cases is each case's output but S00's, by case id, as
// read189Cases gives them: the text with GT190's times left out, and the
// times.
func get190Cases(t *testing.T, rec *termscript.Record) map[string]read189Case {
	t.Helper()

	cases := map[string]read189Case{}
	settled := rec.Settled()

	for _, c := range rec.Cases {
		if c.ID == "S00" {
			continue
		}

		out := get190Terminal.ReplaceAll(settled[c.ID], []byte("${1}*${2}"))

		var rc read189Case

		for _, m := range get190Elapsed.FindAllSubmatch(out, -1) {
			n, err := strconv.Atoi(string(m[1]))
			if err != nil {
				t.Fatal(err)
			}

			rc.elapsed = append(rc.elapsed, n)
		}

		rc.text = get190Elapsed.ReplaceAllString(string(out), "T=*")
		cases[c.ID] = rc
	}

	return cases
}
